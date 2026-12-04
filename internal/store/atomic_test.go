package store

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type failingReader struct{ n int }

func (f *failingReader) Read(p []byte) (int, error) {
	if f.n > 0 {
		f.n--
		return copy(p, "partial"), nil
	}
	return 0, errors.New("boom")
}

func TestWriteStreamAtomicNoPartialFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "stdout.txt")
	if _, err := WriteStreamAtomic(p, &failingReader{n: 3}); err == nil {
		t.Fatal("want error")
	}
	if Exists(p) || Exists(p+".tmp") {
		t.Error("partial or tmp file left behind")
	}
	if _, err := WriteStreamAtomic(p, strings.NewReader("full")); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if string(b) != "full" {
		t.Errorf("content %q", b)
	}
}

func TestWriteJSONAtomic(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a", "x.json")
	if err := WriteJSONAtomic(p, map[string]int{"a": 1}); err != nil {
		t.Fatal(err)
	}
	f, _ := os.Open(p)
	b, _ := io.ReadAll(f)
	_ = f.Close()
	if !strings.Contains(string(b), `"a": 1`) {
		t.Errorf("got %s", b)
	}
}
