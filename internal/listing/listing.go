// Package listing walks the local download tree for `awxlog list` (FR-020).
// It never touches the network or the configuration.
package listing

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jvzantvoort/awxlog/internal/awx"
	"github.com/jvzantvoort/awxlog/internal/store"
	"github.com/jvzantvoort/awxlog/internal/summary"
)

// Entry is data-model.md ListEntry.
type Entry struct {
	Server   string     `json:"server"`
	Org      string     `json:"org"`
	Project  string     `json:"project"`
	ID       int        `json:"id"`
	Kind     string     `json:"kind"`
	Name     string     `json:"name"`
	Status   string     `json:"status"`
	Started  *time.Time `json:"started"`
	Finished *time.Time `json:"finished"`
	Jobs     int        `json:"jobs"`
	Failed   int        `json:"failed"`
	Pending  bool       `json:"pending"`
	Path     string     `json:"path"`
	// SummaryFiles lists every summary.json under the run (for validation).
	SummaryFiles []string `json:"-"`
}

// Filter narrows the listing (contracts/cli.md `list`).
type Filter struct {
	Servers, Orgs, Projects, Statuses []string
	Kind                              string // "", "workflow", "job"
	Since, Until                      *time.Time
	PendingOnly, FailedOnly           bool
	Sort                              string // started (default), id, server
}

func isFailed(status string) bool { return status == "failed" || status == "error" }

func dirs(p string) []os.DirEntry {
	es, err := os.ReadDir(p)
	if err != nil {
		return nil
	}
	out := es[:0]
	for _, e := range es {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e)
		}
	}
	return out
}

// Walk reads every top-level run under root.
func Walk(root string) ([]Entry, error) {
	if _, err := os.Stat(root); err != nil {
		return nil, err
	}
	var out []Entry
	for _, srv := range dirs(root) {
		for _, org := range dirs(filepath.Join(root, srv.Name())) {
			for _, proj := range dirs(filepath.Join(root, srv.Name(), org.Name())) {
				pdir := filepath.Join(root, srv.Name(), org.Name(), proj.Name())
				for _, top := range dirs(pdir) {
					id, err := strconv.Atoi(top.Name())
					if err != nil {
						continue
					}
					if e, ok := entry(root, filepath.Join(pdir, top.Name()), id); ok {
						e.Server, e.Org, e.Project = srv.Name(), org.Name(), proj.Name()
						out = append(out, e)
					}
				}
			}
		}
	}
	return out, nil
}

func entry(root, topDir string, id int) (Entry, bool) {
	e := Entry{ID: id}
	if rel, err := filepath.Rel(root, topDir); err == nil {
		e.Path = filepath.ToSlash(rel)
	}
	main, err := summary.Read(topDir) // workflow summary
	if err != nil {
		main, err = summary.Read(filepath.Join(topDir, strconv.Itoa(id))) // standalone job
	}
	_ = filepath.WalkDir(topDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		switch d.Name() {
		case store.TokenFile:
			e.Pending = true
		case summary.FileName:
			e.SummaryFiles = append(e.SummaryFiles, p)
		}
		return nil
	})
	if err != nil {
		if !e.Pending {
			return e, false // not an awxlog folder
		}
		e.Kind, e.Status = "unknown", "unknown"
		return e, true
	}
	e.Kind, e.Name, e.Status, e.Started, e.Finished = main.Kind, main.Name, main.Status, main.Started, main.Finished
	if main.Kind != awx.KindWorkflowJob {
		e.Jobs = 1
		if isFailed(main.Status) {
			e.Failed = 1
		}
		return e, true
	}
	for _, c := range dirs(topDir) {
		s, err := summary.Read(filepath.Join(topDir, c.Name()))
		if err != nil || s.Kind == awx.KindWorkflowJob {
			continue
		}
		e.Jobs++
		if isFailed(s.Status) {
			e.Failed++
		}
	}
	return e, true
}

func matchAny(v string, want []string) bool {
	if len(want) == 0 {
		return true
	}
	for _, w := range want {
		if strings.EqualFold(v, w) {
			return true
		}
	}
	return false
}

// Apply filters and sorts entries.
func Apply(es []Entry, f Filter) []Entry {
	var out []Entry
	for _, e := range es {
		isWF := e.Kind == awx.KindWorkflowJob
		switch {
		case !matchAny(e.Server, f.Servers), !matchAny(e.Org, f.Orgs), !matchAny(e.Project, f.Projects),
			!matchAny(e.Status, f.Statuses),
			f.Kind == "workflow" && !isWF, f.Kind == "job" && isWF,
			f.PendingOnly && !e.Pending, f.FailedOnly && e.Failed == 0 && !isFailed(e.Status):
			continue
		}
		if f.Since != nil && (e.Started == nil || e.Started.Before(*f.Since)) {
			continue
		}
		if f.Until != nil && (e.Started == nil || !e.Started.Before(*f.Until)) {
			continue
		}
		out = append(out, e)
	}
	started := func(e Entry) time.Time {
		if e.Started == nil {
			return time.Time{}
		}
		return *e.Started
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		switch f.Sort {
		case "id":
			if a.ID != b.ID {
				return a.ID < b.ID
			}
			return a.Server < b.Server
		case "server":
			if a.Server != b.Server {
				return a.Server < b.Server
			}
			return a.ID < b.ID
		}
		if !started(a).Equal(started(b)) {
			return started(a).After(started(b)) // newest first
		}
		return a.ID > b.ID
	})
	return out
}
