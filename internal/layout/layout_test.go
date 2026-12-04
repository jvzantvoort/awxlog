package layout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSanitize(t *testing.T) {
	cases := map[string]string{
		"Ops":             "Ops",
		"a/b\\c:d*e?f":    "a_b_c_d_e_f",
		` "x" <y> |z| `:   `_x_ _y_ _z_`,
		"..hidden..":      "hidden",
		"":                "_unnamed",
		"...":             "_unnamed",
		"con":             "con_",
		"LPT1.txt":        "LPT1.txt_",
		"tab\there":       "tab_here",
		"Café":           "Café",
		"Ünïcödé project": "Ünïcödé project",
	}
	for in, want := range cases {
		if got := Sanitize(in); got != want {
			t.Errorf("Sanitize(%q) = %q, want %q", in, got, want)
		}
	}
	long := strings.Repeat("é", 100)
	got := Sanitize(long)
	if len(got) > MaxNameBytes || !utf8.ValidString(got) {
		t.Errorf("long name not cut on rune boundary: %d bytes, valid=%v", len(got), utf8.ValidString(got))
	}
}

func TestPlaceholders(t *testing.T) {
	if OrgDir("") != NoOrganisation || ProjectDir(false, "") != NoProject || ProjectDir(true, "infra") != Workflows {
		t.Error("placeholders wrong")
	}
	got := TopDir("/r", "srv", OrgDir("Ops"), ProjectDir(false, "infra"), 12)
	if got != filepath.Join("/r", "srv", "Ops", "infra", "12") {
		t.Errorf("TopDir = %s", got)
	}
	if RunDir(got, 12) != filepath.Join(got, "12") {
		t.Error("RunDir")
	}
}

func TestFindExistingAfterRename(t *testing.T) {
	root := t.TempDir()
	old := TopDir(root, "srv", "OldOrg", "proj", 42)
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	got, ok := FindExisting(root, "srv", 42)
	if !ok || got != old {
		t.Fatalf("FindExisting = %q %v", got, ok)
	}
	if _, ok := FindExisting(root, "srv", 4); ok {
		t.Error("must not match a different id")
	}
	if _, ok := FindExisting(root, "other", 42); ok {
		t.Error("must not match another server")
	}
}
