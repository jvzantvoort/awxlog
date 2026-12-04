package cmd

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jvzantvoort/awxlog/internal/awx/fake"
	"github.com/jvzantvoort/awxlog/internal/report"
	"github.com/jvzantvoort/awxlog/internal/store"
)

func addJobs(s *fake.Server, first, n int, org string) {
	for i := range n {
		id := first + i
		s.Add(&fake.Run{
			ID: id, Type: "job", Name: fmt.Sprintf("job-%d", id), Status: "successful",
			Started: "2026-12-03T08:00:00Z", Finished: "2026-12-03T08:01:00Z",
			Organization: &fake.Named{ID: 1, Name: org}, Project: &fake.Named{ID: 2, Name: "infra"},
			Template: &fake.Named{ID: 3, Name: "tpl"}, Stdout: "ok\n",
		})
	}
}

func decodeReport(t *testing.T, out string) *report.RequestReport {
	t.Helper()
	r := &report.RequestReport{}
	if err := json.Unmarshal([]byte(out), r); err != nil {
		t.Fatalf("report json: %v\n%s", err, out)
	}
	return r
}

// US2-1: two servers, 10 + 15 runs -> 25 folders. Also checks dedupe of workflow children.
func TestUpdateTwoServers(t *testing.T) {
	e := newEnv(t, "a", "b")
	addJobs(e.servers["a"], 100, 10, "Ops")
	addJobs(e.servers["b"], 200, 15, "Ops")
	out, errOut, code := e.run(append([]string{"update", "-o", "json", "-j", "3"}, fixtureWindow...)...)
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	r := decodeReport(t, out)
	total := 0
	for _, s := range r.Servers {
		total += s.Counts.Downloaded
	}
	if total != 25 {
		t.Errorf("downloaded %d, want 25", total)
	}
	mustExist(t, e.path("a", "Ops", "infra", "109", "109", "summary.json"), e.path("b", "Ops", "infra", "214", "214", "summary.json"))
	if r.Window == nil || r.Window.By != "started" {
		t.Errorf("window missing: %+v", r.Window)
	}
}

func TestUpdateDedupesWorkflowChildren(t *testing.T) {
	e := newEnv(t, "srv")
	e.load("srv", "workflow_5000")
	out, _, code := e.run(append([]string{"update", "-o", "json"}, fixtureWindow...)...)
	if code != 0 {
		t.Fatal(out)
	}
	r := decodeReport(t, out)
	if len(r.Servers[0].Runs) != 1 || r.Servers[0].Runs[0].ID != 5000 {
		t.Errorf("want only workflow 5000: %+v", r.Servers[0].Runs)
	}
	mustNotExist(t, e.path("srv", "Ops", "infra"))
}

// US2-2: one server down -> others complete, exit 1; all down -> exit 3.
func TestUpdateServerDown(t *testing.T) {
	e := newEnv(t, "up", "down")
	addJobs(e.servers["up"], 100, 2, "Ops")
	e.servers["down"].Close()
	out, _, code := e.run(append([]string{"update"}, fixtureWindow...)...)
	if code != 1 {
		t.Errorf("exit %d, want 1\n%s", code, out)
	}
	if !strings.Contains(out, "down:") || !strings.Contains(out, "unreachable") {
		t.Errorf("report should name the unreachable server: %s", out)
	}
	mustExist(t, e.path("up", "Ops", "infra", "100", "100", "summary.json"))

	_, _, code = e.run(append([]string{"update", "-s", "down"}, fixtureWindow...)...)
	if code != 3 {
		t.Errorf("all unreachable: exit %d, want 3", code)
	}
	if _, _, code = e.run("update", "-s", "nope"); code != 2 {
		t.Errorf("unknown server: exit %d, want 2", code)
	}
}

// US2-3: --org filter.
func TestUpdateOrgFilter(t *testing.T) {
	e := newEnv(t, "srv")
	addJobs(e.servers["srv"], 100, 2, "Ops")
	addJobs(e.servers["srv"], 200, 3, "Dev")
	out, _, code := e.run(append([]string{"update", "--org", "Ops", "-o", "json"}, fixtureWindow...)...)
	if code != 0 {
		t.Fatal(out)
	}
	r := decodeReport(t, out)
	if n := len(r.Servers[0].Runs); n != 2 {
		t.Errorf("want 2 Ops runs, got %d", n)
	}
	mustNotExist(t, e.path("srv", "Dev"))
}

func TestUpdateWindowAndDryRun(t *testing.T) {
	e := newEnv(t, "srv")
	addJobs(e.servers["srv"], 100, 1, "Ops")
	if _, _, code := e.run("update", "--since", "2026-12-04", "--until", "2026-12-05"); code != 0 {
		t.Fatal(code)
	}
	mustNotExist(t, e.path("srv"))
	out, _, code := e.run(append([]string{"update", "--dry-run"}, fixtureWindow...)...)
	if code != 0 || !strings.Contains(out, "downloaded") || !strings.Contains(out, "dry run") {
		t.Errorf("dry run: %d %s", code, out)
	}
	mustNotExist(t, e.path("srv"))
	if _, _, code := e.run("update", "--since", "garbage"); code != 2 {
		t.Errorf("bad --since: exit %d", code)
	}
}

// US3-1..3: running -> token; finished -> refreshed + token removed; then reused with no artifact calls.
func TestUpdateTokenLifecycle(t *testing.T) {
	e := newEnv(t, "srv")
	e.load("srv", "job_1234_successful")
	s := e.servers["srv"]
	s.Update(1234, running)
	dir := e.path("srv", "Ops", "infra", "1234", "1234")
	args := append([]string{"update"}, fixtureWindow...)

	out, _, code := e.run(args...)
	if code != 0 || !strings.Contains(out, "pending") {
		t.Fatalf("first: %d %s", code, out)
	}
	if tok := readToken(t, dir); tok.Reason != store.ReasonNotFinal {
		t.Errorf("token: %+v", tok)
	}

	s.Update(1234, func(r *fake.Run) {
		r.Status, r.Finished = "successful", "2026-12-03T08:01:00Z"
		r.Stdout += "PLAY RECAP\n"
	})
	out, _, _ = e.run(args...)
	if !strings.Contains(out, "refreshed") {
		t.Errorf("second: %s", out)
	}
	mustNotExist(t, filepath.Join(dir, store.TokenFile))
	var sum map[string]any
	readJSON(t, filepath.Join(dir, "summary.json"), &sum)
	if sum["status"] != "successful" {
		t.Errorf("summary not refreshed: %v", sum["status"])
	}

	s.ResetHits()
	out, _, _ = e.run(args...)
	if !strings.Contains(out, "reused") {
		t.Errorf("third: %s", out)
	}
	for _, p := range []string{"jobs/1234/", "jobs/1234/stdout/", "jobs/1234/job_events/", "jobs/1234/job_host_summaries/"} {
		if h := s.Hits(p); h != 0 {
			t.Errorf("reuse must not fetch artifacts: %s hit %d times", p, h)
		}
	}
}

// US4-4: retries exhausted on a target -> incomplete token kept, exit 1, retried next time.
func TestUpdateRetriesExhausted(t *testing.T) {
	e := newEnv(t, "srv")
	e.load("srv", "job_1234_successful")
	s := e.servers["srv"]
	s.FailNext("jobs/1234/job_events/", http.StatusServiceUnavailable, 50)
	args := append([]string{"update"}, fixtureWindow...)
	out, _, code := e.run(args...)
	if code != 1 || !strings.Contains(out, "failed") {
		t.Errorf("exit %d: %s", code, out)
	}
	dir := e.path("srv", "Ops", "infra", "1234", "1234")
	tok := readToken(t, dir)
	if tok.Reason != store.ReasonIncomplete || len(tok.Missing) != 1 || tok.Missing[0] != "events.jsonl" {
		t.Errorf("token: %+v", tok)
	}
	mustExist(t, filepath.Join(dir, "stdout.txt"))

	s.ClearFaults()
	out, _, code = e.run(args...)
	if code != 0 {
		t.Errorf("after recovery: %d %s", code, out)
	}
	mustNotExist(t, filepath.Join(dir, store.TokenFile))
}
