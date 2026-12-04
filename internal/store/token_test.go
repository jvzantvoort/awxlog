package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTokenRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if HasPending(dir) {
		t.Fatal("fresh dir has token")
	}
	if err := WritePending(dir, Token{Status: "running", Reason: ReasonNotFinal, Missing: []string{"x"}, ToolVersion: "v1"}); err != nil {
		t.Fatal(err)
	}
	tok, ok, err := ReadPending(dir)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	if tok.Reason != ReasonNotFinal || len(tok.Missing) != 0 || tok.Status != "running" {
		t.Errorf("not_final must have empty missing: %+v", tok)
	}
	if tok.WrittenAt.Location() != time.UTC || tok.WrittenAt.IsZero() {
		t.Errorf("written_at must be UTC: %v", tok.WrittenAt)
	}
	b, _ := os.ReadFile(filepath.Join(dir, TokenFile))
	if want := `"missing": []`; !strings.Contains(string(b), want) {
		t.Errorf("file should contain %s: %s", want, b)
	}
	if err := RemovePending(dir); err != nil || HasPending(dir) {
		t.Fatal("remove failed")
	}
	if err := RemovePending(dir); err != nil {
		t.Fatal("removing an absent token must not error")
	}
}

func TestCorruptTokenStillPending(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, TokenFile), []byte("{garbage"), 0o644)
	if _, ok, _ := ReadPending(dir); !ok {
		t.Error("corrupt token must count as pending")
	}
}

// TestStateMachine walks the transitions of data-model.md TokenFile.
func TestStateMachine(t *testing.T) {
	cases := []struct {
		status  string
		final   bool
		missing []string
		reason  string // "" = complete (token removed)
	}{
		{"running", false, nil, ReasonNotFinal},
		{"running", false, []string{"events"}, ReasonIncomplete},
		{"successful", true, []string{"stdout"}, ReasonIncomplete},
		{"failed", true, nil, ""},
	}
	for _, c := range cases {
		tok := FinalToken(c.status, c.final, c.missing, "v")
		switch {
		case c.reason == "" && tok != nil:
			t.Errorf("%+v: want complete, got %+v", c, tok)
		case c.reason != "" && (tok == nil || tok.Reason != c.reason):
			t.Errorf("%+v: want %s, got %+v", c, c.reason, tok)
		}
	}
}

func TestDecide(t *testing.T) {
	dir := t.TempDir()
	if Decide(dir, false) != Downloaded {
		t.Error("empty dir -> downloaded")
	}
	_ = WritePending(dir, Token{Reason: ReasonInterrupted})
	if Decide(dir, false) != Refreshed {
		t.Error("token -> refreshed")
	}
	_ = os.WriteFile(filepath.Join(dir, MarkerFile), []byte("{}"), 0o644)
	if Decide(dir, false) != Refreshed {
		t.Error("summary + token -> refreshed")
	}
	_ = RemovePending(dir)
	if Decide(dir, false) != Reused {
		t.Error("summary, no token -> reused")
	}
	if Decide(dir, true) != Refreshed {
		t.Error("force -> refreshed")
	}
}
