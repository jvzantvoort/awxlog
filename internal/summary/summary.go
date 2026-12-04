// Package summary builds summary.json (contracts/summary.schema.json, FR-016).
package summary

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/jvzantvoort/awxlog/internal/awx"
)

// SchemaVersion of summary.json.
const SchemaVersion = 1

// FileName of the summary in every run folder.
const FileName = "summary.json"

// Ref is an {id,name} reference (nullable in JSON).
type Ref struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// HostCounts aggregates host summaries.
type HostCounts struct {
	OK          int `json:"ok"`
	Changed     int `json:"changed"`
	Failed      int `json:"failed"`
	Unreachable int `json:"unreachable"`
	Skipped     int `json:"skipped"`
}

// FailedTask is one failed/unreachable task result (R12).
type FailedTask struct {
	Host  string  `json:"host"`
	Task  string  `json:"task"`
	Play  *string `json:"play"`
	Role  *string `json:"role"`
	Event string  `json:"event"`
	Msg   *string `json:"msg"`
}

// Child is one workflow node in a workflow summary.
type Child struct {
	NodeID  int     `json:"node_id"`
	JobID   *int    `json:"job_id"`
	Kind    *string `json:"kind"`
	Name    *string `json:"name"`
	Status  string  `json:"status"`
	Project *Ref    `json:"project"`
	Path    *string `json:"path"`
}

// Targets lists which artifacts were saved.
type Targets struct {
	Present []string `json:"present"`
	Missing []string `json:"missing"`
}

// Summary is summary.json.
type Summary struct {
	SchemaVersion    int          `json:"schema_version"`
	Server           string       `json:"server"`
	ServerType       string       `json:"server_type"`
	ServerVersion    *string      `json:"server_version"`
	ID               int          `json:"id"`
	Kind             string       `json:"kind"`
	Name             string       `json:"name"`
	Status           string       `json:"status"`
	Final            bool         `json:"final"`
	Organization     *Ref         `json:"organization"`
	Project          *Ref         `json:"project"`
	Template         *Ref         `json:"template"`
	Inventory        *Ref         `json:"inventory"`
	Limit            *string      `json:"limit"`
	LaunchType       *string      `json:"launch_type"`
	LaunchedBy       *string      `json:"launched_by"`
	Started          *time.Time   `json:"started"`
	Finished         *time.Time   `json:"finished"`
	ElapsedSeconds   *float64     `json:"elapsed_seconds"`
	TopLevelID       int          `json:"top_level_id"`
	ParentWorkflowID *int         `json:"parent_workflow_id"`
	HostCounts       *HostCounts  `json:"host_counts,omitempty"`
	FailedHosts      []string     `json:"failed_hosts"`
	UnreachableHosts []string     `json:"unreachable_hosts"`
	FailedTasks      []FailedTask `json:"failed_tasks"`
	Children         []Child      `json:"children,omitempty"`
	Targets          Targets      `json:"targets"`
	DownloadedAt     time.Time    `json:"downloaded_at"`
	ToolVersion      string       `json:"tool_version"`
}

// Server identifies where a run came from.
type Server struct {
	Name    string
	Type    string
	Version string
}

func ref(n *awx.Named) *Ref {
	if n == nil {
		return nil
	}
	return &Ref{ID: n.ID, Name: n.Name}
}

func strp(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// New builds the identity/timing part of a summary (US1).
func New(srv Server, j *awx.UnifiedJob, topID, parentWF int, toolVersion string) *Summary {
	st := srv.Type
	if st == "" {
		st = "unknown"
	}
	s := &Summary{
		SchemaVersion: SchemaVersion,
		Server:        srv.Name, ServerType: st, ServerVersion: strp(srv.Version),
		ID: j.ID, Kind: j.Type, Name: j.Name, Status: j.Status, Final: awx.IsFinal(j.Status),
		Organization: ref(j.SummaryFields.Organization), Project: ref(j.SummaryFields.Project),
		Template: ref(j.Template()), Inventory: ref(j.SummaryFields.Inventory),
		Limit: strp(j.Limit), LaunchType: strp(j.LaunchType), LaunchedBy: strp(j.LaunchedBy()),
		Started: utc(j.Started), Finished: utc(j.Finished),
		TopLevelID:       topID,
		FailedHosts:      []string{},
		UnreachableHosts: []string{},
		FailedTasks:      []FailedTask{},
		Targets:          Targets{Present: []string{}, Missing: []string{}},
		DownloadedAt:     time.Now().UTC().Truncate(time.Second),
		ToolVersion:      toolVersion,
	}
	if j.Started != nil {
		e := j.Elapsed
		s.ElapsedSeconds = &e
	}
	if parentWF != 0 {
		s.ParentWorkflowID = &parentWF
	}
	return s
}

// AddHostSummaries fills host_counts, failed_hosts and unreachable_hosts (US5).
func (s *Summary) AddHostSummaries(hs []awx.HostSummary) {
	if len(hs) == 0 {
		return
	}
	hc := &HostCounts{}
	for _, h := range hs {
		hc.OK += h.OK
		hc.Changed += h.Changed
		hc.Failed += h.Failures
		hc.Unreachable += h.Dark
		hc.Skipped += h.Skipped
		if h.Failures > 0 {
			s.FailedHosts = append(s.FailedHosts, h.Host())
		}
		if h.Dark > 0 {
			s.UnreachableHosts = append(s.UnreachableHosts, h.Host())
		}
	}
	sort.Strings(s.FailedHosts)
	sort.Strings(s.UnreachableHosts)
	s.HostCounts = hc
}

// SetTargets records present/missing targets.
func (s *Summary) SetTargets(present, missing []string) {
	s.Targets = Targets{Present: nonNil(present), Missing: nonNil(missing)}
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// Write stores the summary atomically via the given writer function.
func (s *Summary) Write(dir string, write func(path string, v any) error) error {
	return write(filepath.Join(dir, FileName), s)
}

// Read loads a summary.json from dir.
func Read(dir string) (*Summary, error) {
	b, err := os.ReadFile(filepath.Join(dir, FileName))
	if err != nil {
		return nil, err
	}
	var s Summary
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}
