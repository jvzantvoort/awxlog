// Package report holds the RequestReport (data-model.md RequestReport) and
// its rendering and exit-code mapping (R14).
package report

import (
	"sync"
	"time"

	"github.com/jvzantvoort/awxlog/internal/store"
)

// Exit codes (R14).
const (
	ExitOK      = 0
	ExitPartial = 1
	ExitUsage   = 2
	ExitNothing = 3
)

// RunEntry is one top-level run (data-model.md RequestReport.runs[]).
type RunEntry struct {
	ID      int           `json:"id"`
	Kind    string        `json:"kind"`
	Path    string        `json:"path"`
	Outcome store.Outcome `json:"outcome"`
	Status  string        `json:"status"`
	Error   string        `json:"error,omitempty"`
	// Note carries extra info, e.g. where a requested child job was placed.
	Note string `json:"note,omitempty"`
}

// Counts per outcome.
type Counts struct {
	Downloaded int `json:"downloaded"`
	Refreshed  int `json:"refreshed"`
	Reused     int `json:"reused"`
	Pending    int `json:"pending"`
	Failed     int `json:"failed"`
	Locked     int `json:"locked"`
}

// ServerReport is the per-server section.
type ServerReport struct {
	Name      string     `json:"name"`
	Reachable bool       `json:"reachable"`
	Error     string     `json:"error,omitempty"`
	Counts    Counts     `json:"counts"`
	Runs      []RunEntry `json:"runs"`
}

// Window is the time window of an update request.
type Window struct {
	Since time.Time `json:"since"`
	Until time.Time `json:"until"`
	By    string    `json:"by"`
}

// RequestReport is the result of update/get.
type RequestReport struct {
	StartedAt  time.Time       `json:"started_at"`
	FinishedAt time.Time       `json:"finished_at"`
	Window     *Window         `json:"window,omitempty"`
	DryRun     bool            `json:"dry_run,omitempty"`
	Servers    []*ServerReport `json:"servers"`
	ExitCode   int             `json:"exit_code"`

	mu sync.Mutex
}

// New starts a report.
func New() *RequestReport {
	return &RequestReport{StartedAt: time.Now().UTC().Truncate(time.Second), Servers: []*ServerReport{}}
}

// Server returns (creating) the section for name.
func (r *RequestReport) Server(name string) *ServerReport {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.Servers {
		if s.Name == name {
			return s
		}
	}
	s := &ServerReport{Name: name, Reachable: true, Runs: []RunEntry{}}
	r.Servers = append(r.Servers, s)
	return s
}

// Unreachable marks a server as failed.
func (r *RequestReport) Unreachable(name string, err error) {
	s := r.Server(name)
	r.mu.Lock()
	defer r.mu.Unlock()
	s.Reachable = false
	s.Error = err.Error()
}

// Add records a run outcome (safe for concurrent use).
func (r *RequestReport) Add(server string, e RunEntry) {
	s := r.Server(server)
	r.mu.Lock()
	defer r.mu.Unlock()
	s.Runs = append(s.Runs, e)
	switch e.Outcome {
	case store.Downloaded:
		s.Counts.Downloaded++
	case store.Refreshed:
		s.Counts.Refreshed++
	case store.Reused:
		s.Counts.Reused++
	case store.Pending:
		s.Counts.Pending++
	case store.Failed:
		s.Counts.Failed++
	case store.Locked:
		s.Counts.Locked++
	}
}

// Finish stamps the end time and exit code.
func (r *RequestReport) Finish() int {
	r.FinishedAt = time.Now().UTC().Truncate(time.Second)
	r.ExitCode = r.computeExit()
	return r.ExitCode
}

// computeExit implements R14 (code 2 is raised by the CLI for usage errors).
func (r *RequestReport) computeExit() int {
	if len(r.Servers) == 0 {
		return ExitOK
	}
	unreachable, problems := 0, 0
	for _, s := range r.Servers {
		if !s.Reachable {
			unreachable++
		}
		problems += s.Counts.Failed + s.Counts.Locked
	}
	switch {
	case unreachable == len(r.Servers):
		return ExitNothing
	case unreachable > 0 || problems > 0:
		return ExitPartial
	}
	return ExitOK
}
