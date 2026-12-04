package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jvzantvoort/awxlog/internal/awx/fake"
	"github.com/jvzantvoort/awxlog/internal/store"
)

// Fixed window around the fixtures (2026-12-02 .. 2026-12-03).
var fixtureWindow = []string{"--since", "2026-12-01T00:00:00Z", "--until", "2026-12-05T00:00:00Z"}

type testEnv struct {
	t       *testing.T
	root    string
	cfg     string
	servers map[string]*fake.Server
	extra   map[string]string // extra YAML lines per server
	ctx     context.Context
}

func noSleep(context.Context, time.Duration) error { return nil }

// newEnv starts one fake server per name and writes a config that trusts
// their certificates via ca_file and reads tokens from the environment.
func newEnv(t *testing.T, names ...string) *testEnv {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	e := &testEnv{t: t, root: filepath.Join(t.TempDir(), "out"), servers: map[string]*fake.Server{}, extra: map[string]string{}, ctx: context.Background()}
	for _, n := range names {
		tok := "tok-" + n + "-s3cr3t"
		s := fake.New(fake.Options{Token: tok})
		t.Cleanup(s.Close)
		e.servers[n] = s
		t.Setenv(envName(n), tok)
	}
	e.writeConfig()
	return e
}

func envName(server string) string {
	return "AWXLOG_TEST_TOKEN_" + strings.ToUpper(strings.NewReplacer("-", "_", ".", "_").Replace(server))
}

func (e *testEnv) writeConfig() {
	dir := e.t.TempDir()
	var b strings.Builder
	b.WriteString("servers:\n")
	for n, s := range e.servers {
		fmt.Fprintf(&b, "  %s:\n    url: %s\n    token_env: %s\n    ca_file: %s\n    retries: 3\n    retry_wait: 1ms\n",
			n, s.URL, envName(n), s.WriteCA(dir))
		if x := e.extra[n]; x != "" {
			b.WriteString(x)
		}
	}
	e.cfg = filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(e.cfg, []byte(b.String()), 0o600); err != nil {
		e.t.Fatal(err)
	}
}

func (e *testEnv) load(server string, fixtures ...string) {
	e.t.Helper()
	for _, f := range fixtures {
		if err := e.servers[server].Load(filepath.Join("..", "testdata", f, "fixture.json")); err != nil {
			e.t.Fatal(err)
		}
	}
}

func (e *testEnv) run(args ...string) (string, string, int) {
	var out, errb bytes.Buffer
	full := append([]string{"--config", e.cfg, "-d", e.root}, args...)
	code := runWith(e.ctx, full, &out, &errb, noSleep)
	return out.String(), errb.String(), code
}

func (e *testEnv) path(parts ...string) string {
	return filepath.Join(append([]string{e.root}, parts...)...)
}

func mustExist(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("expected %s to exist", p)
		}
	}
}

func mustNotExist(t *testing.T, paths ...string) {
	t.Helper()
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			t.Errorf("expected %s NOT to exist", p)
		}
	}
}

func readToken(t *testing.T, dir string) store.Token {
	t.Helper()
	tok, ok, err := store.ReadPending(dir)
	if err != nil || !ok {
		t.Fatalf("no token in %s (%v)", dir, err)
	}
	return tok
}

func readJSON(t *testing.T, p string, v any) {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", p, err)
	}
}

var jobTargets = []string{"job.json", "stdout.txt", "extra_vars.json", "host_summaries.json", "events.jsonl", "summary.json"}

func writeFile(t *testing.T, p, body string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}
