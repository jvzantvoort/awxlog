package fetch_test

import (
	"bufio"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jvzantvoort/awxlog/internal/awx/fake"
	"github.com/jvzantvoort/awxlog/internal/fetch"
	"github.com/jvzantvoort/awxlog/internal/store"
)

// Large-log edge case: 200 MB of stdout and 100k events stream to disk
// without holding them in memory.
func TestLargeLogConstantMemory(t *testing.T) {
	if testing.Short() {
		t.Skip("large-log test skipped in -short mode")
	}
	const (
		mb       = 1 << 20
		logSize  = 200 * mb
		nEvents  = 100_000
		heapCap  = 64 * mb
		lineSize = 128
	)
	line := strings.Repeat("x", lineSize-1) + "\n"
	evs := make([]map[string]any, nEvents)
	for i := range evs {
		evs[i] = map[string]any{"counter": i + 1, "event": "runner_on_ok", "host_name": "h", "task": "t"}
	}
	s := fake.New(fake.Options{Token: "tok"})
	t.Cleanup(s.Close)
	s.Add(&fake.Run{
		ID: 1, Type: "job", Name: "big", Status: "successful", Started: "2026-12-03T08:00:00Z", Finished: "2026-12-03T09:00:00Z",
		Organization: &fake.Named{ID: 1, Name: "Ops"}, Project: &fake.Named{ID: 1, Name: "p"}, Events: evs,
		StdoutFunc: func(w http.ResponseWriter) {
			bw := bufio.NewWriterSize(w, 1<<16)
			for range logSize / lineSize {
				_, _ = bw.WriteString(line)
			}
			_ = bw.Flush()
		},
	})
	c := newClient(t, s)
	tl := top(t, c, 1)
	runtime.GC()
	var base runtime.MemStats
	runtime.ReadMemStats(&base)

	var peak atomic.Uint64
	stop := make(chan struct{})
	go func() {
		var ms runtime.MemStats
		for {
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
				runtime.ReadMemStats(&ms)
				if ms.HeapAlloc > peak.Load() {
					peak.Store(ms.HeapAlloc)
				}
			}
		}
	}()
	root := t.TempDir()
	e := fetch.New(c, fetch.Options{Root: root}).TopLevel(context.Background(), tl)
	close(stop)
	if e.Outcome != store.Downloaded {
		t.Fatalf("outcome %s: %s", e.Outcome, e.Error)
	}
	dir := filepath.Join(root, "srv", "Ops", "p", "1", "1")
	fi, err := os.Stat(filepath.Join(dir, "stdout.txt"))
	if err != nil || fi.Size() != logSize {
		t.Errorf("stdout size %v, want %d (%v)", fi.Size(), logSize, err)
	}
	f, _ := os.Open(filepath.Join(dir, "events.jsonl"))
	defer f.Close()
	n := 0
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		n++
	}
	if n != nEvents {
		t.Errorf("events: %d lines, want %d", n, nEvents)
	}
	// The fake server's fixture lives in the same process; measure growth above it.
	growth := int64(peak.Load()) - int64(base.HeapAlloc)
	if growth > heapCap {
		t.Errorf("heap grew %d MB during the download, budget %d MB", growth/mb, heapCap/mb)
	}
	t.Logf("heap growth %d MB (baseline %d MB)", growth/mb, base.HeapAlloc/mb)
}
