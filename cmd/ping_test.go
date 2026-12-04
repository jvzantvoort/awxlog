package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPing(t *testing.T) {
	e := newEnv(t, "good", "lab")
	e.extra["lab"] = "    insecure_skip_verify: true\n"
	e.writeConfig()
	out, errOut, code := e.run("ping")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	for _, col := range []string{"SERVER", "URL", "API_PATH", "TYPE", "VERSION", "TLS", "AUTH", "RESULT"} {
		if !strings.Contains(out, col) {
			t.Errorf("missing column %s", col)
		}
	}
	if !strings.Contains(out, "custom-ca") || !strings.Contains(out, "UNVERIFIED") {
		t.Errorf("TLS modes: %s", out)
	}
	if !strings.Contains(errOut, "TLS verification disabled") || !strings.Contains(errOut, "server=lab") {
		t.Errorf("warning: %s", errOut)
	}

	out, _, _ = e.run("ping", "-o", "json", "-s", "good")
	var res []pingResult
	if err := json.Unmarshal([]byte(out), &res); err != nil || len(res) != 1 || res[0].Auth != "ok" || res[0].APIPath != "/api/v2/" {
		t.Errorf("json: %v %+v", err, res)
	}
}

func TestPingFailures(t *testing.T) {
	e := newEnv(t, "srv")
	t.Setenv(envName("srv"), "wrong-token")
	out, _, code := e.run("ping")
	if code != 1 || !strings.Contains(out, "failed") {
		t.Errorf("bad token: exit %d %s", code, out)
	}
	if _, _, code := e.run("ping", "--insecure"); code != 2 {
		t.Errorf("--insecure without --server: exit %d", code)
	}
	if _, _, code := e.run("update", "--insecure"); code != 2 {
		t.Errorf("update --insecure without --server: exit %d", code)
	}
}

func TestPingUntrusted(t *testing.T) {
	e := newEnv(t, "srv")
	e.extra["srv"] = ""
	// rewrite the config without ca_file
	cfg := strings.Builder{}
	cfg.WriteString("servers:\n  srv:\n    url: " + e.servers["srv"].URL + "\n    token_env: " + envName("srv") + "\n")
	writeFile(t, e.cfg, cfg.String())
	_, errOut, code := e.run("ping")
	if code != 1 || !strings.Contains(errOut, "certificate not trusted") || !strings.Contains(errOut, "ca_file") {
		t.Errorf("exit %d: %s", code, errOut)
	}
}
