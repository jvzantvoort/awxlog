// Package fake is an in-memory AWX/AAP API for tests (TLS, pagination,
// request counters, fault injection). It is not used by the awxlog binary.
package fake

import (
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Named mirrors an {id,name} reference.
type Named struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Node is a workflow node in a fixture.
type Node struct {
	ID       int    `json:"id"`
	JobID    int    `json:"job_id"`
	Name     string `json:"name"`
	DoNotRun bool   `json:"do_not_run"`
	Success  []int  `json:"success_nodes"`
	Failure  []int  `json:"failure_nodes"`
	Always   []int  `json:"always_nodes"`
}

// Run is a simplified unified job in a fixture.
type Run struct {
	ID            int              `json:"id"`
	Type          string           `json:"type"`
	Name          string           `json:"name"`
	Status        string           `json:"status"`
	Started       string           `json:"started"`
	Finished      string           `json:"finished"`
	Elapsed       float64          `json:"elapsed"`
	Organization  *Named           `json:"organization"`
	Project       *Named           `json:"project"`
	Template      *Named           `json:"template"`
	Inventory     *Named           `json:"inventory"`
	ExtraVars     string           `json:"extra_vars"`
	Limit         string           `json:"limit"`
	LaunchType    string           `json:"launch_type"`
	CreatedBy     string           `json:"created_by"`
	Parent        int              `json:"parent"` // parent workflow job id
	Stdout        string           `json:"stdout"`
	HostSummaries []map[string]any `json:"host_summaries"`
	Events        []map[string]any `json:"events"`
	Nodes         []Node           `json:"nodes"`
	// StdoutFunc, when set, streams the log (large-log tests).
	StdoutFunc func(w http.ResponseWriter) `json:"-"`
}

// Fixture is the testdata file format.
type Fixture struct {
	Runs []*Run `json:"runs"`
}

// Options configures the server.
type Options struct {
	Token string
	User  string
	Pass  string
	// Prefix is the API path, default /api/v2/ (use /api/controller/v2/ for AAP 2.5).
	Prefix string
	Plain  bool
	// Type is reported via config/ ("awx", "aap", "ascender").
	Type string
}

// Server is a running fake AWX.
type Server struct {
	*httptest.Server
	opt Options

	mu     sync.Mutex
	runs   map[int]*Run
	hits   map[string]int
	faults map[string][]fault
}

// New starts a fake server; it is closed via t.Cleanup by the caller.
func New(opt Options) *Server {
	if opt.Prefix == "" {
		opt.Prefix = "/api/v2/"
	}
	if opt.Type == "" {
		opt.Type = "awx"
	}
	s := &Server{opt: opt, runs: map[int]*Run{}, hits: map[string]int{}, faults: map[string][]fault{}}
	h := http.HandlerFunc(s.handle)
	if opt.Plain {
		s.Server = httptest.NewServer(h)
	} else {
		s.Server = httptest.NewTLSServer(h)
	}
	return s
}

// CAPEM returns the server certificate as PEM (for ca_file).
func (s *Server) CAPEM() []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
}

// WriteCA writes the CA PEM into dir and returns its path.
func (s *Server) WriteCA(dir string) string {
	p := filepath.Join(dir, "fake-ca.pem")
	_ = os.WriteFile(p, s.CAPEM(), 0o600)
	return p
}

// Add registers runs.
func (s *Server) Add(runs ...*Run) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range runs {
		s.runs[r.ID] = r
	}
}

// Load reads a fixture JSON file and registers its runs.
func (s *Server) Load(path string) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var f Fixture
	if err := json.Unmarshal(b, &f); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	s.Add(f.Runs...)
	return nil
}

// Update mutates a run under the lock (e.g. running -> successful).
func (s *Server) Update(id int, fn func(r *Run)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r := s.runs[id]; r != nil {
		fn(r)
	}
}

// Remove deletes a run.
func (s *Server) Remove(id int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.runs, id)
}

// Hits returns how many requests hit a path (relative to the API prefix, e.g. "jobs/1/stdout/").
func (s *Server) Hits(rel string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hits[s.opt.Prefix+rel]
}

// TotalHits returns the number of requests whose path contains substr.
func (s *Server) TotalHits(substr string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for p, c := range s.hits {
		if strings.Contains(p, substr) {
			n += c
		}
	}
	return n
}

// ResetHits clears the counters.
func (s *Server) ResetHits() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hits = map[string]int{}
}

var collections = map[string]string{
	"jobs": "job", "workflow_jobs": "workflow_job", "ad_hoc_commands": "ad_hoc_command",
	"project_updates": "project_update", "inventory_updates": "inventory_update", "system_jobs": "system_job",
}

func (s *Server) authorized(r *http.Request) bool {
	h := r.Header.Get("Authorization")
	if s.opt.Token != "" && h == "Bearer "+s.opt.Token {
		return true
	}
	if s.opt.User != "" {
		want := "Basic " + base64.StdEncoding.EncodeToString([]byte(s.opt.User+":"+s.opt.Pass))
		return h == want
	}
	return false
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.hits[r.URL.Path]++
	f, hasFault := s.popFault(r.URL.Path)
	s.mu.Unlock()
	if hasFault && f.apply(w) {
		return
	}
	if !strings.HasPrefix(r.URL.Path, s.opt.Prefix) {
		http.NotFound(w, r)
		return
	}
	rel := strings.TrimPrefix(r.URL.Path, s.opt.Prefix)
	if rel == "ping/" {
		writeJSON(w, map[string]any{"version": "24.6.1", "ha": false})
		return
	}
	if !s.authorized(r) {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, map[string]any{"detail": "Authentication credentials were not provided."})
		return
	}
	parts := strings.Split(strings.Trim(rel, "/"), "/")
	q := r.URL.Query()
	s.mu.Lock()
	defer s.mu.Unlock()

	switch {
	case rel == "config/":
		name := map[string]string{"awx": "AWX", "aap": "Red Hat Ansible Automation Platform", "ascender": "Ascender"}[s.opt.Type]
		writeJSON(w, map[string]any{"version": "24.6.1", "license_info": map[string]any{"product_name": name}})
	case rel == "unified_jobs/":
		s.list(w, r, s.filterUnified(q))
	case rel == "workflow_job_nodes/":
		job, _ := strconv.Atoi(q.Get("job"))
		var items []any
		if c := s.runs[job]; c != nil && c.Parent != 0 {
			if p := s.runs[c.Parent]; p != nil {
				for _, n := range p.Nodes {
					if n.JobID == job {
						items = append(items, s.nodeJSON(p, n))
					}
				}
			}
		}
		s.list(w, r, items)
	case len(parts) >= 2 && collections[parts[0]] != "":
		id, err := strconv.Atoi(parts[1])
		run := s.runs[id]
		if err != nil || run == nil || run.Type != collections[parts[0]] {
			w.WriteHeader(http.StatusNotFound)
			writeJSON(w, map[string]any{"detail": "Not found."})
			return
		}
		s.runResource(w, r, run, parts[2:])
	default:
		w.WriteHeader(http.StatusNotFound)
		writeJSON(w, map[string]any{"detail": "Not found."})
	}
}

func (s *Server) runResource(w http.ResponseWriter, r *http.Request, run *Run, sub []string) {
	if len(sub) == 0 {
		writeJSON(w, s.runJSON(run))
		return
	}
	switch sub[0] {
	case "stdout":
		if r.URL.Query().Get("format") != "txt_download" {
			http.Error(w, "fake only supports txt_download", http.StatusBadRequest)
			return
		}
		// Like AWX: the text renderer is not acceptable to a JSON-only client.
		if a := r.Header.Get("Accept"); a == "application/json" {
			http.Error(w, "Could not satisfy the request Accept header.", http.StatusNotAcceptable)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		if run.StdoutFunc != nil {
			fn := run.StdoutFunc
			s.mu.Unlock()
			fn(w)
			s.mu.Lock()
			return
		}
		_, _ = w.Write([]byte(run.Stdout))
	case "job_host_summaries":
		items := make([]any, 0, len(run.HostSummaries))
		for _, h := range run.HostSummaries {
			items = append(items, h)
		}
		s.list(w, r, items)
	case "job_events", "events":
		after, _ := strconv.Atoi(r.URL.Query().Get("counter__gt"))
		counter := func(i int) int {
			switch v := run.Events[i]["counter"].(type) {
			case float64:
				return int(v)
			case int:
				return v
			}
			return i + 1
		}
		start := sort.Search(len(run.Events), func(i int) bool { return counter(i) > after })
		s.listFunc(w, r, len(run.Events)-start, func(i int) any {
			e := run.Events[start+i]
			ev := make(map[string]any, len(e)+1)
			for k, v := range e {
				ev[k] = v
			}
			ev["counter"] = counter(start + i)
			return ev
		})
	case "workflow_nodes":
		var items []any
		for _, n := range run.Nodes {
			items = append(items, s.nodeJSON(run, n))
		}
		s.list(w, r, items)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func named(n *Named) any {
	if n == nil {
		return nil
	}
	return map[string]any{"id": n.ID, "name": n.Name}
}

func ts(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func (s *Server) runJSON(r *Run) map[string]any {
	sf := map[string]any{}
	if r.Organization != nil {
		sf["organization"] = named(r.Organization)
	}
	if r.Project != nil {
		sf["project"] = named(r.Project)
	}
	if r.Inventory != nil {
		sf["inventory"] = named(r.Inventory)
	}
	if r.Template != nil {
		switch r.Type {
		case "job":
			sf["job_template"] = named(r.Template)
		case "workflow_job":
			sf["workflow_job_template"] = named(r.Template)
		}
		sf["unified_job_template"] = named(r.Template)
	}
	if r.CreatedBy != "" {
		sf["created_by"] = map[string]any{"id": 1, "username": r.CreatedBy}
	}
	launch := r.LaunchType
	if launch == "" {
		launch = "manual"
	}
	if r.Parent != 0 {
		launch = "workflow"
		if p := s.runs[r.Parent]; p != nil && r.Type == "job" {
			sf["source_workflow_job"] = map[string]any{"id": p.ID, "name": p.Name, "status": p.Status}
		}
	}
	return map[string]any{
		"id": r.ID, "type": r.Type, "name": r.Name, "status": r.Status,
		"started": ts(r.Started), "finished": ts(r.Finished), "elapsed": r.Elapsed,
		"launch_type": launch, "limit": r.Limit, "extra_vars": r.ExtraVars,
		"summary_fields": sf, "url": fmt.Sprintf("%s%ss/%d/", s.opt.Prefix, r.Type, r.ID),
	}
}

func (s *Server) nodeJSON(wf *Run, n Node) map[string]any {
	sf := map[string]any{"unified_job_template": map[string]any{"id": n.ID, "name": n.Name}}
	var job any
	if n.JobID != 0 {
		if c := s.runs[n.JobID]; c != nil {
			sf["job"] = map[string]any{"id": c.ID, "name": c.Name, "type": c.Type, "status": c.Status}
			job = c.ID
		}
	}
	nz := func(v []int) []int {
		if v == nil {
			return []int{}
		}
		return v
	}
	return map[string]any{
		"id": n.ID, "identifier": fmt.Sprintf("node-%d", n.ID), "workflow_job": wf.ID, "job": job,
		"success_nodes": nz(n.Success), "failure_nodes": nz(n.Failure), "always_nodes": nz(n.Always),
		"do_not_run": n.DoNotRun, "summary_fields": sf,
	}
}

func (s *Server) filterUnified(q url.Values) []any {
	// Mirror real AWX: `type` takes a comma-separated list, while `type__in`
	// on the computed type field matches nothing.
	if q.Get("type__in") != "" {
		return nil
	}
	types := map[string]bool{}
	for _, t := range strings.Split(q.Get("type"), ",") {
		if t != "" {
			types[t] = true
		}
	}
	tsFilter := func(val, op, bound string) bool {
		if bound == "" {
			return true
		}
		if val == "" {
			return false
		}
		v, err1 := time.Parse(time.RFC3339Nano, val)
		b, err2 := time.Parse(time.RFC3339Nano, bound)
		if err1 != nil || err2 != nil {
			return false
		}
		if op == "gte" {
			return !v.Before(b)
		}
		return v.Before(b)
	}
	ids := make([]int, 0, len(s.runs))
	for id := range s.runs {
		ids = append(ids, id)
	}
	sort.Ints(ids)
	var out []any
	for _, id := range ids {
		r := s.runs[id]
		if want := q.Get("id"); want != "" && want != strconv.Itoa(id) {
			continue
		}
		if len(types) > 0 && !types[r.Type] {
			continue
		}
		if !tsFilter(r.Started, "gte", q.Get("started__gte")) || !tsFilter(r.Started, "lt", q.Get("started__lt")) ||
			!tsFilter(r.Finished, "gte", q.Get("finished__gte")) || !tsFilter(r.Finished, "lt", q.Get("finished__lt")) {
			continue
		}
		out = append(out, s.runJSON(r))
	}
	return out
}

func (s *Server) list(w http.ResponseWriter, r *http.Request, items []any) {
	s.listFunc(w, r, len(items), func(i int) any { return items[i] })
}

// listFunc paginates n lazily built items.
func (s *Server) listFunc(w http.ResponseWriter, r *http.Request, n int, item func(i int) any) {
	q := r.URL.Query()
	size, _ := strconv.Atoi(q.Get("page_size"))
	if size <= 0 {
		size = 25
	}
	pg, _ := strconv.Atoi(q.Get("page"))
	if pg <= 0 {
		pg = 1
	}
	start := (pg - 1) * size
	end := min(start+size, n)
	res := []any{}
	for i := start; i < end; i++ {
		res = append(res, item(i))
	}
	var next any
	if end < n {
		nq := r.URL.Query()
		nq.Set("page", strconv.Itoa(pg+1))
		next = r.URL.Path + "?" + nq.Encode()
	}
	writeJSON(w, map[string]any{"count": n, "next": next, "previous": nil, "results": res})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
