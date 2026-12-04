package summary_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jvzantvoort/awxlog/internal/awx"
	"github.com/jvzantvoort/awxlog/internal/summary"
)

type fixture struct {
	Runs []struct {
		ID            int               `json:"id"`
		HostSummaries []awx.HostSummary `json:"host_summaries"`
		Events        []json.RawMessage `json:"events"`
	} `json:"runs"`
}

func TestFailedJobSummary(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "job_2000_failed", "fixture.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fx fixture
	if err := json.Unmarshal(b, &fx); err != nil {
		t.Fatal(err)
	}
	run := fx.Runs[0]
	start := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	j := awx.UnifiedJob{ID: 2000, Type: "job", Name: "patch-db", Status: "failed", Started: &start, Elapsed: 300}
	s := summary.New(summary.Server{Name: "srv", Type: "awx", Version: "24.6.1"}, &j, 2000, 0, "test")
	s.AddHostSummaries(run.HostSummaries)
	agg := &summary.Aggregator{}
	for _, raw := range run.Events {
		var ev awx.Event
		_ = json.Unmarshal(raw, &ev)
		agg.Observe(ev)
	}
	s.FailedTasks = agg.FailedTasks()
	s.SetTargets([]string{"job.json"}, nil)

	if strings.Join(s.FailedHosts, ",") != "db1" || strings.Join(s.UnreachableHosts, ",") != "db2" {
		t.Errorf("hosts: failed=%v unreachable=%v", s.FailedHosts, s.UnreachableHosts)
	}
	if len(s.FailedTasks) != 3 {
		t.Fatalf("want 3 failed tasks (ignore_errors excluded), got %+v", s.FailedTasks)
	}
	events := []string{}
	for _, ft := range s.FailedTasks {
		events = append(events, ft.Event)
		if ft.Host == "db3" {
			t.Error("ignore_errors failure must be excluded")
		}
	}
	if strings.Join(events, ",") != "runner_on_failed,runner_on_unreachable,runner_item_on_failed" {
		t.Errorf("events: %v", events)
	}
	if ft := s.FailedTasks[0]; ft.Task != "Install packages" || ft.Role == nil || *ft.Role != "common" || ft.Msg == nil {
		t.Errorf("first task: %+v", ft)
	}
	if m := s.FailedTasks[2].Msg; m == nil || len([]rune(*m)) != summary.MaxMsg {
		t.Errorf("msg must be cut to %d chars", summary.MaxMsg)
	}
	if s.HostCounts == nil || s.HostCounts.Failed != 1 || s.HostCounts.Unreachable != 1 {
		t.Errorf("host counts: %+v", s.HostCounts)
	}
	if err := summary.ValidateValue(s); err != nil {
		t.Errorf("schema: %v", err)
	}
}

func TestMinimalAndWorkflowSummariesValidate(t *testing.T) {
	j := awx.UnifiedJob{ID: 7, Type: "ad_hoc_command", Status: "running"}
	s := summary.New(summary.Server{Name: "srv"}, &j, 7, 0, "test")
	if s.ServerType != "unknown" || s.Final {
		t.Errorf("%+v", s)
	}
	if err := summary.ValidateValue(s); err != nil {
		t.Errorf("minimal: %v", err)
	}
	w := awx.UnifiedJob{ID: 5000, Type: "workflow_job", Status: "failed"}
	ws := summary.New(summary.Server{Name: "srv", Type: "aap"}, &w, 5000, 0, "test")
	id, kind, path := 5001, "job", "5001"
	ws.Children = []summary.Child{{NodeID: 1, JobID: &id, Kind: &kind, Status: "failed", Path: &path}, {NodeID: 2, Status: "not_run"}}
	if err := summary.ValidateValue(ws); err != nil {
		t.Errorf("workflow: %v", err)
	}
	if err := summary.Validate([]byte(`{"schema_version": 2}`)); err == nil {
		t.Error("invalid document accepted")
	}
}
