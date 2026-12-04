package cmd

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/jvzantvoort/awxlog/internal/listing"
)

func TestListCommand(t *testing.T) {
	e := newEnv(t, "srv")
	e.load("srv", "workflow_5000", "job_1234_successful")
	if _, errOut, code := e.run(append([]string{"update"}, fixtureWindow...)...); code != 0 {
		t.Fatal(errOut)
	}
	// list must work without servers and without a config file
	e.servers["srv"].Close()
	e.cfg = "/nonexistent/awxlog.yaml"
	run := func(args ...string) (string, int) {
		t.Helper()
		var out strings.Builder
		code := runWith(e.ctx, append([]string{"-d", e.root}, args...), &out, &strings.Builder{}, noSleep)
		return out.String(), code
	}

	out, code := run("list")
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	for _, col := range []string{"SERVER", "ORG", "PROJECT", "ID", "KIND", "STATUS", "STARTED", "JOBS", "FAILED", "PENDING"} {
		if !strings.Contains(out, col) {
			t.Errorf("missing column %s", col)
		}
	}
	if !strings.Contains(out, "5000") || !strings.Contains(out, "1234") {
		t.Errorf("table: %s", out)
	}

	out, _ = run("list", "--kind", "workflow", "--failed", "-o", "json")
	var es []listing.Entry
	if err := json.Unmarshal([]byte(out), &es); err != nil || len(es) != 1 || es[0].ID != 5000 || es[0].Jobs != 3 || es[0].Failed != 1 {
		t.Errorf("json: %v %+v", err, es)
	}

	out, _ = run("list", "-o", "name", "--sort", "id")
	if strings.TrimSpace(out) != "srv/Ops/infra/1234\nsrv/Ops/_workflows/5000" {
		t.Errorf("name output: %q", out)
	}

	out, _ = run("list", "--pending", "-o", "json")
	if strings.TrimSpace(out) != "[]" {
		t.Errorf("no pending runs expected: %s", out)
	}

	var errOut strings.Builder
	if code := runWith(e.ctx, []string{"-d", e.root, "list", "--validate-summaries"}, &strings.Builder{}, &errOut, noSleep); code != 0 || errOut.Len() != 0 {
		t.Errorf("summaries must validate: %s", errOut.String())
	}

	if _, code := run("list", "--kind", "bogus"); code != 2 {
		t.Errorf("bad --kind: exit %d", code)
	}
	if out, code := run("list", "-d", t.TempDir()+"/missing"); code != 0 || !strings.Contains(out, "SERVER") {
		t.Errorf("missing root: %d %s", code, out)
	}
}
