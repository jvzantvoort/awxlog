package fetch_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jvzantvoort/awxlog/internal/awx"
	"github.com/jvzantvoort/awxlog/internal/awx/fake"
	"github.com/jvzantvoort/awxlog/internal/config"
	"github.com/jvzantvoort/awxlog/internal/fetch"
	"github.com/jvzantvoort/awxlog/internal/report"
	"github.com/jvzantvoort/awxlog/internal/resolve"
	"github.com/jvzantvoort/awxlog/internal/store"
)

func newClient(t *testing.T, s *fake.Server) *awx.Client {
	t.Helper()
	r := 2
	c, err := awx.New(&config.ServerConfig{Name: "srv", URL: s.URL, Token: "tok", InsecureSkipVerify: true, Timeout: 10 * time.Second, Retries: &r, RetryWait: time.Millisecond}, awx.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func top(t *testing.T, c *awx.Client, id int) resolve.TopLevelRun {
	t.Helper()
	tl, err := resolve.NewResolver(c).Get(context.Background(), "job", id)
	if err != nil {
		t.Fatal(err)
	}
	return tl
}

// Edge: two awxlog processes on the same root and run -> one gets "locked",
// the other completes and the files are intact.
func TestConcurrentRunnersSameRun(t *testing.T) {
	s := fake.New(fake.Options{Token: "tok"})
	t.Cleanup(s.Close)
	_ = s.Load(filepath.Join("..", "..", "testdata", "job_1234_successful", "fixture.json"))
	release := make(chan struct{})
	started := make(chan struct{})
	s.Update(1234, func(r *fake.Run) {
		r.StdoutFunc = func(w http.ResponseWriter) {
			close(started)
			<-release
			_, _ = w.Write([]byte("full log\n"))
		}
	})
	root := t.TempDir()
	c := newClient(t, s)
	tl := top(t, c, 1234)

	rep1, rep2 := report.New(), report.New()
	done := make(chan struct{})
	go func() {
		fetch.Run(context.Background(), []fetch.Job{{Fetcher: fetch.New(c, fetch.Options{Root: root}), Top: tl}}, 1, rep1)
		close(done)
	}()
	<-started
	// second "process": its own client and fetcher on the same root
	fetch.Run(context.Background(), []fetch.Job{{Fetcher: fetch.New(newClient(t, s), fetch.Options{Root: root}), Top: tl}}, 1, rep2)
	close(release)
	<-done

	if o := rep2.Servers[0].Runs[0].Outcome; o != store.Locked {
		t.Errorf("second runner outcome = %s, want locked", o)
	}
	if o := rep1.Servers[0].Runs[0].Outcome; o != store.Downloaded {
		t.Errorf("first runner outcome = %s", o)
	}
	dir := filepath.Join(root, "srv", "Ops", "infra", "1234", "1234")
	b, err := os.ReadFile(filepath.Join(dir, "stdout.txt"))
	if err != nil || string(b) != "full log\n" || store.HasPending(dir) {
		t.Errorf("files not intact: %q %v pending=%v", b, err, store.HasPending(dir))
	}
	if rep2.Finish() != report.ExitPartial {
		t.Error("locked run must make the exit code 1")
	}
}
