package cmd

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jvzantvoort/awxlog/internal/awx/fake"
)

// SC-008 / FR-007: no secret ever appears in output, logs or downloaded files.
func TestSecretsNeverLeak(t *testing.T) {
	e := newEnv(t, "tok")
	e.load("tok", "workflow_5000", "job_2000_failed")

	// a second server using username/password
	pw := "pa55-w0rd-XYZ"
	basic := fake.New(fake.Options{User: "admin", Pass: pw})
	t.Cleanup(basic.Close)
	_ = basic.Load(filepath.Join("..", "testdata", "job_1234_successful", "fixture.json"))
	e.servers["basic"] = basic
	t.Setenv("AWXLOG_TEST_PW", pw)
	e.writeConfig()
	cfg, _ := os.ReadFile(e.cfg)
	cfg = []byte(strings.Replace(string(cfg), "    token_env: "+envName("basic")+"\n", "    username: admin\n    password_env: AWXLOG_TEST_PW\n", 1))
	writeFile(t, e.cfg, string(cfg))

	secrets := []string{os.Getenv(envName("tok")), pw}
	var all strings.Builder
	for _, args := range [][]string{
		append([]string{"--log-level", "debug", "--log-format", "json", "update", "-o", "json"}, fixtureWindow...),
		{"--log-level", "debug", "get", "job", "2000", "-s", "tok", "--force"},
		{"--log-level", "debug", "ping"},
		{"--log-level", "debug", "list", "-o", "json"},
	} {
		out, errOut, code := e.run(args...)
		if code != 0 {
			t.Errorf("%v: exit %d\n%s", args, code, errOut)
		}
		all.WriteString(out + errOut)
	}
	// a failing auth path too
	t.Setenv(envName("tok"), "wrong-"+secrets[0])
	out, errOut, _ := e.run("--log-level", "debug", "ping")
	all.WriteString(out + errOut)

	_ = filepath.WalkDir(e.root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			all.Write(b)
		}
		return nil
	})
	text := all.String()
	if !strings.Contains(text, "events.jsonl") && !strings.Contains(text, "runner_on") {
		t.Fatal("sanity: nothing was downloaded")
	}
	for _, s := range secrets {
		if strings.Contains(text, s) {
			t.Errorf("secret %q leaked", s[:4]+"…")
		}
	}
}
