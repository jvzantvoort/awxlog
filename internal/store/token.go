package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// TokenFile is the visible in-progress marker (data-model.md TokenFile).
const TokenFile = "awxlog.pending" //nolint:gosec // G101: a file name, not a credential

// Token reasons (data-model.md TokenFile.reason).
const (
	ReasonNotFinal    = "not_final"
	ReasonIncomplete  = "incomplete"
	ReasonInterrupted = "interrupted"
)

// Token is the content of awxlog.pending.
type Token struct {
	WrittenAt   time.Time `json:"written_at"`
	Status      string    `json:"status"`
	Reason      string    `json:"reason"`
	Missing     []string  `json:"missing"`
	ToolVersion string    `json:"tool_version"`
}

// WritePending writes the token atomically. WrittenAt is set to now (UTC)
// when zero; Missing is forced empty for not_final (data-model.md TokenFile.missing).
func WritePending(dir string, t Token) error {
	if t.WrittenAt.IsZero() {
		t.WrittenAt = time.Now().UTC()
	}
	t.WrittenAt = t.WrittenAt.UTC().Truncate(time.Second)
	if t.Missing == nil || t.Reason == ReasonNotFinal {
		t.Missing = []string{}
	}
	return WriteJSONAtomic(filepath.Join(dir, TokenFile), t)
}

// ReadPending reads the token; ok=false when absent.
func ReadPending(dir string) (Token, bool, error) {
	var t Token
	b, err := os.ReadFile(filepath.Join(dir, TokenFile))
	if errors.Is(err, os.ErrNotExist) {
		return t, false, nil
	}
	if err != nil {
		return t, false, err
	}
	if err := json.Unmarshal(b, &t); err != nil {
		// A corrupt token still means "not complete".
		return Token{Reason: ReasonInterrupted}, true, nil
	}
	return t, true, nil
}

// HasPending reports whether dir has a token.
func HasPending(dir string) bool { return Exists(filepath.Join(dir, TokenFile)) }

// RemovePending deletes the token (no error when absent).
func RemovePending(dir string) error {
	err := os.Remove(filepath.Join(dir, TokenFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// FinalToken decides the token after all targets were attempted: nil means
// the folder is COMPLETE and the token must be removed (FR-015a).
func FinalToken(status string, final bool, missing []string, toolVersion string) *Token {
	switch {
	case len(missing) > 0:
		return &Token{Status: status, Reason: ReasonIncomplete, Missing: missing, ToolVersion: toolVersion}
	case !final:
		return &Token{Status: status, Reason: ReasonNotFinal, ToolVersion: toolVersion}
	}
	return nil
}
