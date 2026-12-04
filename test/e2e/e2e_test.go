//go:build e2e

// Package e2e is an optional smoke test against a real AWX/AAP/Ascender
// server. Run with:
//
//	AWXLOG_E2E_URL=https://awx.lab AWXLOG_E2E_TOKEN=... [AWXLOG_E2E_INSECURE=1] \
//	  go test -tags e2e ./test/e2e/...
package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/jvzantvoort/awxlog/cmd"
	"github.com/jvzantvoort/awxlog/internal/report"
)

func TestE2E(t *testing.T) {
	url, token := os.Getenv("AWXLOG_E2E_URL"), os.Getenv("AWXLOG_E2E_TOKEN")
	if url == "" || token == "" {
		t.Skip("AWXLOG_E2E_URL / AWXLOG_E2E_TOKEN not set")
	}
	t.Setenv("AWXLOG_E2E_TOKEN_VALUE", token)
	dir := t.TempDir()
	cfg := fmt.Sprintf("servers:\n  e2e:\n    url: %s\n    token_env: AWXLOG_E2E_TOKEN_VALUE\n", url)
	if os.Getenv("AWXLOG_E2E_INSECURE") != "" {
		cfg += "    insecure_skip_verify: true\n"
	}
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (string, int) {
		var out, errb bytes.Buffer
		code := cmd.Run(context.Background(), append([]string{"--config", cfgPath, "-d", filepath.Join(dir, "out")}, args...), &out, &errb)
		t.Logf("awxlog %v -> %d\n%s", args, code, errb.String())
		return out.String(), code
	}
	if _, code := run("ping"); code != 0 {
		t.Fatalf("ping failed")
	}
	if _, code := run("update", "--since", "1d"); code != 0 {
		t.Fatalf("first update failed")
	}
	out, code := run("update", "--since", "1d", "-o", "json")
	if code != 0 {
		t.Fatalf("second update failed")
	}
	var r report.RequestReport
	if err := json.Unmarshal([]byte(out), &r); err != nil {
		t.Fatal(err)
	}
	for _, s := range r.Servers {
		for _, e := range s.Runs {
			if e.Outcome != "reused" && e.Outcome != "pending" && e.Outcome != "refreshed" {
				t.Errorf("run %d: outcome %s on repeat", e.ID, e.Outcome)
			}
		}
	}
}
