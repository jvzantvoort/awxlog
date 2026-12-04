package listing

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jvzantvoort/awxlog/internal/store"
)

func writeSummary(t *testing.T, dir, kind, status, started string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	body := `{"kind":"` + kind + `","status":"` + status + `","name":"n","started":"` + started + `"}`
	if err := os.WriteFile(filepath.Join(dir, "summary.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tree(t *testing.T) string {
	root := t.TempDir()
	wf := filepath.Join(root, "awx", "Ops", "_workflows", "5000")
	writeSummary(t, wf, "workflow_job", "failed", "2026-12-03T10:00:00Z")
	writeSummary(t, filepath.Join(wf, "5001"), "job", "successful", "2026-12-03T10:00:05Z")
	writeSummary(t, filepath.Join(wf, "5002"), "job", "failed", "2026-12-03T10:10:00Z")
	writeSummary(t, filepath.Join(wf, "5100"), "workflow_job", "successful", "2026-12-03T10:10:00Z")
	writeSummary(t, filepath.Join(root, "awx", "Ops", "infra", "1234", "1234"), "job", "successful", "2026-12-01T08:00:00Z")
	running := filepath.Join(root, "aap", "Dev", "app", "77", "77")
	writeSummary(t, running, "job", "running", "2026-12-04T08:00:00Z")
	_ = store.WritePending(running, store.Token{Reason: store.ReasonNotFinal})
	_ = os.MkdirAll(filepath.Join(root, "awx", "Ops", "infra", "notanid"), 0o755)
	return root
}

func TestWalk(t *testing.T) {
	es, err := Walk(tree(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(es) != 3 {
		t.Fatalf("want 3 entries, got %+v", es)
	}
	byID := map[int]Entry{}
	for _, e := range es {
		byID[e.ID] = e
	}
	wf := byID[5000]
	if wf.Kind != "workflow_job" || wf.Jobs != 2 || wf.Failed != 1 || wf.Pending || wf.Path != "awx/Ops/_workflows/5000" || len(wf.SummaryFiles) != 4 {
		t.Errorf("workflow entry: %+v", wf)
	}
	if j := byID[1234]; j.Jobs != 1 || j.Failed != 0 || j.Server != "awx" || j.Project != "infra" {
		t.Errorf("job entry: %+v", j)
	}
	if !byID[77].Pending {
		t.Error("77 should be pending")
	}
}

func TestApply(t *testing.T) {
	es, _ := Walk(tree(t))
	ids := func(es []Entry) []int {
		var out []int
		for _, e := range es {
			out = append(out, e.ID)
		}
		return out
	}
	check := func(name string, f Filter, want ...int) {
		t.Helper()
		got := ids(Apply(es, f))
		if len(got) != len(want) {
			t.Errorf("%s: got %v want %v", name, got, want)
			return
		}
		for i := range got {
			if got[i] != want[i] {
				t.Errorf("%s: got %v want %v", name, got, want)
				return
			}
		}
	}
	since := time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)
	until := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	check("default newest first", Filter{}, 77, 5000, 1234)
	check("sort id", Filter{Sort: "id"}, 77, 1234, 5000)
	check("sort server", Filter{Sort: "server"}, 77, 1234, 5000)
	check("kind workflow", Filter{Kind: "workflow"}, 5000)
	check("kind job", Filter{Kind: "job"}, 77, 1234)
	check("server", Filter{Servers: []string{"awx"}}, 5000, 1234)
	check("org", Filter{Orgs: []string{"dev"}}, 77)
	check("project", Filter{Projects: []string{"infra"}}, 1234)
	check("status", Filter{Statuses: []string{"failed"}}, 5000)
	check("pending", Filter{PendingOnly: true}, 77)
	check("failed", Filter{FailedOnly: true}, 5000)
	check("since/until", Filter{Since: &since, Until: &until}, 5000)
}
