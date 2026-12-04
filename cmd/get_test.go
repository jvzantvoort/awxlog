package cmd

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jvzantvoort/awxlog/internal/awx/fake"
	"github.com/jvzantvoort/awxlog/internal/store"
	"github.com/jvzantvoort/awxlog/internal/summary"
)

// US1-1: a finished standalone job is stored at <srv>/Ops/infra/1234/1234/.
func TestGetStandaloneJob(t *testing.T) {
	e := newEnv(t, "srv")
	e.load("srv", "job_1234_successful")
	out, errOut, code := e.run("get", "job", "1234")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	dir := e.path("srv", "Ops", "infra", "1234", "1234")
	for _, f := range jobTargets {
		mustExist(t, filepath.Join(dir, f))
	}
	mustNotExist(t, filepath.Join(dir, store.TokenFile))
	if !strings.Contains(out, "downloaded") || !strings.Contains(out, "srv/Ops/infra/1234") {
		t.Errorf("report: %s", out)
	}
	log, _ := os.ReadFile(filepath.Join(dir, "stdout.txt"))
	if !strings.Contains(string(log), "# job 1234") {
		t.Errorf("stdout: %q", log)
	}
	var ev map[string]any
	readJSON(t, filepath.Join(dir, "extra_vars.json"), &ev)
	if ev["db_password"] != "$encrypted$" {
		t.Errorf("masked value must stay masked: %v", ev)
	}
	events, _ := os.ReadFile(filepath.Join(dir, "events.jsonl"))
	if n := strings.Count(string(events), "\n"); n != 4 {
		t.Errorf("events.jsonl lines = %d", n)
	}
}

// US1-2: workflow 5000 with children; the do_not_run node gets no folder.
func TestGetWorkflow(t *testing.T) {
	e := newEnv(t, "srv")
	e.load("srv", "workflow_5000")
	out, errOut, code := e.run("get", "workflow", "5000")
	if code != 0 {
		t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
	}
	wf := e.path("srv", "Ops", "_workflows", "5000")
	mustExist(t, filepath.Join(wf, "workflow.json"), filepath.Join(wf, "workflow_nodes.json"), filepath.Join(wf, "summary.json"))
	for _, id := range []string{"5001", "5002", "5003"} {
		for _, f := range jobTargets {
			mustExist(t, filepath.Join(wf, id, f))
		}
	}
	entries, _ := os.ReadDir(wf)
	dirs := 0
	for _, en := range entries {
		if en.IsDir() {
			dirs++
		}
	}
	if dirs != 3 {
		t.Errorf("want 3 child folders, got %d", dirs)
	}
	s, err := summary.Read(wf)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Children) != 4 || s.Children[3].Status != "not_run" {
		t.Errorf("children: %+v", s.Children)
	}
	if s.Children[0].Project == nil || s.Children[0].Project.Name != "app" {
		t.Errorf("child project must be the real project: %+v", s.Children[0].Project)
	}
	mustNotExist(t, filepath.Join(wf, store.TokenFile))
}

// US1-3: unknown job -> exit 1, clear message, no folders.
func TestGetUnknownJob(t *testing.T) {
	e := newEnv(t, "srv")
	_, errOut, code := e.run("get", "job", "9999")
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(errOut, `server "srv": job 9999 not found`) {
		t.Errorf("stderr: %s", errOut)
	}
	mustNotExist(t, e.root)
}

// Edge cases: no project -> _no_project/_no_organisation; a child job pulls in its workflow.
func TestGetEdgeCases(t *testing.T) {
	e := newEnv(t, "srv")
	e.load("srv", "adhoc_7000", "workflow_5000", "workflow_6000_nested")

	// ad hoc commands are fetched through `update --type ad_hoc_command`
	if _, errOut, code := e.run(append([]string{"update", "--type", "ad_hoc_command"}, fixtureWindow...)...); code != 0 {
		t.Fatalf("update adhoc: %d %s", code, errOut)
	}
	mustExist(t, e.path("srv", "_no_organisation", "_no_project", "7000", "7000", "stdout.txt"))

	out, errOut, code := e.run("get", "job", "5002")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	mustExist(t, e.path("srv", "Ops", "_workflows", "5000", "5002", "summary.json"))
	mustNotExist(t, e.path("srv", "Ops", "infra", "5002"))
	if !strings.Contains(out, "part of workflow 5000") {
		t.Errorf("should say where the job was placed: %s", out)
	}

	// nested workflow: inner workflow files in <top>/6100, its job next to it
	if _, errOut, code := e.run("get", "job", "6101"); code != 0 {
		t.Fatalf("nested: %d %s", code, errOut)
	}
	top := e.path("srv", "Ops", "_workflows", "6000")
	mustExist(t, filepath.Join(top, "workflow.json"), filepath.Join(top, "6100", "workflow.json"),
		filepath.Join(top, "6101", "stdout.txt"), filepath.Join(top, "6001", "stdout.txt"))
	s, _ := summary.Read(filepath.Join(top, "6101"))
	if s == nil || s.TopLevelID != 6000 || s.ParentWorkflowID == nil || *s.ParentWorkflowID != 6100 {
		t.Errorf("nested job summary: %+v", s)
	}
}

func running(r *fake.Run) {
	r.Status, r.Finished = "running", ""
}

// US3-4: a running workflow: token on the workflow and on running children only.
func TestGetRunningWorkflow(t *testing.T) {
	e := newEnv(t, "srv")
	e.load("srv", "workflow_5000")
	s := e.servers["srv"]
	s.Update(5000, running)
	s.Update(5003, running)
	out, errOut, code := e.run("get", "workflow", "5000")
	if code != 0 {
		t.Fatalf("exit %d: %s %s", code, out, errOut)
	}
	wf := e.path("srv", "Ops", "_workflows", "5000")
	if tok := readToken(t, wf); tok.Reason != store.ReasonNotFinal || tok.Status != "running" {
		t.Errorf("workflow token: %+v", tok)
	}
	readToken(t, filepath.Join(wf, "5003"))
	mustNotExist(t, filepath.Join(wf, "5001", store.TokenFile), filepath.Join(wf, "5002", store.TokenFile))
	if !strings.Contains(out, "pending") {
		t.Errorf("outcome should be pending: %s", out)
	}

	// finish it: finished children are reused, the rest refreshed, tokens gone
	s.Update(5000, func(r *fake.Run) { r.Status, r.Finished = "failed", "2026-12-03T10:30:00Z" })
	s.Update(5003, func(r *fake.Run) { r.Status, r.Finished = "failed", "2026-12-03T10:30:00Z" })
	s.ResetHits()
	out, _, code = e.run("get", "workflow", "5000")
	if code != 0 || !strings.Contains(out, "refreshed") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if s.Hits("jobs/5001/stdout/") != 0 || s.Hits("jobs/5003/stdout/") != 1 {
		t.Errorf("finished child must be reused: 5001=%d 5003=%d", s.Hits("jobs/5001/stdout/"), s.Hits("jobs/5003/stdout/"))
	}
	mustNotExist(t, filepath.Join(wf, store.TokenFile), filepath.Join(wf, "5003", store.TokenFile))
}

// US3-5: --force downloads a complete folder again.
func TestGetForce(t *testing.T) {
	e := newEnv(t, "srv")
	e.load("srv", "job_1234_successful")
	if _, _, code := e.run("get", "job", "1234"); code != 0 {
		t.Fatal(code)
	}
	s := e.servers["srv"]
	s.ResetHits()
	out, _, _ := e.run("get", "job", "1234")
	if !strings.Contains(out, "reused") || s.Hits("jobs/1234/stdout/") != 0 {
		t.Errorf("second get should reuse: %s hits=%d", out, s.Hits("jobs/1234/stdout/"))
	}
	out, _, _ = e.run("get", "job", "1234", "--force")
	if !strings.Contains(out, "refreshed") || s.Hits("jobs/1234/stdout/") != 1 {
		t.Errorf("--force should refresh: %s hits=%d", out, s.Hits("jobs/1234/stdout/"))
	}
}

// Edge: cancelling mid-download leaves an "interrupted" token.
func TestGetInterrupted(t *testing.T) {
	e := newEnv(t, "srv")
	e.load("srv", "job_1234_successful")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	e.ctx = ctx
	e.servers["srv"].Update(1234, func(r *fake.Run) {
		r.StdoutFunc = func(w http.ResponseWriter) {
			_, _ = w.Write([]byte("first part\n"))
			w.(http.Flusher).Flush()
			cancel()
			time.Sleep(200 * time.Millisecond)
		}
	})
	_, _, code := e.run("get", "job", "1234")
	if code == 0 {
		t.Error("interrupted run must not exit 0")
	}
	dir := e.path("srv", "Ops", "infra", "1234", "1234")
	if tok := readToken(t, dir); tok.Reason != store.ReasonInterrupted {
		t.Errorf("token reason = %s", tok.Reason)
	}
	mustNotExist(t, filepath.Join(dir, "stdout.txt"), filepath.Join(dir, "summary.json"))
}

func TestGetUsageErrors(t *testing.T) {
	e := newEnv(t, "a", "b")
	if _, _, code := e.run("get", "job", "1"); code != 2 {
		t.Errorf("several servers without --server: exit %d", code)
	}
	if _, _, code := e.run("get", "job", "x", "-s", "a"); code != 2 {
		t.Errorf("bad id: exit %d", code)
	}
	if _, _, code := e.run("get", "job", "1", "-s", "nope"); code != 2 {
		t.Errorf("unknown server: exit %d", code)
	}
}
