// Package resolve finds top-level runs: the outermost workflow a run belongs
// to, or the run itself (R7), and the runs in a time window.
package resolve

import (
	"context"
	"fmt"
	"sync"

	"github.com/jvzantvoort/awxlog/internal/awx"
)

// TopLevelRun is data-model.md TopLevelRun (the path is resolved by fetch).
type TopLevelRun struct {
	Server string
	Run    awx.UnifiedJob
	// Requested is the run the user/window selected when it differs from Run.
	Requested *awx.UnifiedJob
}

// IsWorkflow reports whether the top-level run is a workflow job.
func (t TopLevelRun) IsWorkflow() bool { return t.Run.Type == awx.KindWorkflowJob }

// Resolver memoises parent lookups for the duration of one command.
type Resolver struct {
	c      *awx.Client
	mu     sync.Mutex
	parent map[int]int // run id -> parent workflow id (0 = none)
	wf     map[int]awx.UnifiedJob
}

// NewResolver creates a resolver for one server.
func NewResolver(c *awx.Client) *Resolver {
	return &Resolver{c: c, parent: map[int]int{}, wf: map[int]awx.UnifiedJob{}}
}

// Client returns the underlying client.
func (r *Resolver) Client() *awx.Client { return r.c }

// Get fetches a run by kind/id and resolves its top-level run.
func (r *Resolver) Get(ctx context.Context, kind string, id int) (TopLevelRun, error) {
	j, _, err := r.c.GetRun(ctx, kind, id)
	if err != nil {
		if awx.IsNotFound(err) {
			return TopLevelRun{}, &NotFoundError{Server: r.c.Name, Kind: kind, ID: id}
		}
		return TopLevelRun{}, err
	}
	return r.Top(ctx, j)
}

// Top walks parents until no parent workflow remains (R7).
func (r *Resolver) Top(ctx context.Context, j awx.UnifiedJob) (TopLevelRun, error) {
	cur := j
	for depth := 0; depth < 32; depth++ {
		pid, err := r.parentOf(ctx, &cur)
		if err != nil {
			return TopLevelRun{}, err
		}
		if pid == 0 {
			t := TopLevelRun{Server: r.c.Name, Run: cur}
			if cur.ID != j.ID {
				jj := j
				t.Requested = &jj
			}
			return t, nil
		}
		wf, err := r.workflow(ctx, pid)
		if err != nil {
			return TopLevelRun{}, err
		}
		cur = wf
	}
	return TopLevelRun{}, fmt.Errorf("server %q: workflow nesting too deep for run %d", r.c.Name, j.ID)
}

func (r *Resolver) parentOf(ctx context.Context, j *awx.UnifiedJob) (int, error) {
	r.mu.Lock()
	pid, ok := r.parent[j.ID]
	r.mu.Unlock()
	if ok {
		return pid, nil
	}
	pid, err := r.c.ParentWorkflowOf(ctx, j)
	if err != nil {
		return 0, err
	}
	r.mu.Lock()
	r.parent[j.ID] = pid
	r.mu.Unlock()
	return pid, nil
}

func (r *Resolver) workflow(ctx context.Context, id int) (awx.UnifiedJob, error) {
	r.mu.Lock()
	wf, ok := r.wf[id]
	r.mu.Unlock()
	if ok {
		return wf, nil
	}
	wf, _, err := r.c.GetRun(ctx, awx.KindWorkflowJob, id)
	if err != nil {
		return wf, err
	}
	r.mu.Lock()
	r.wf[id] = wf
	r.mu.Unlock()
	return wf, nil
}

// NotFoundError is returned when the requested run does not exist (US1-3).
type NotFoundError struct {
	Server string
	Kind   string
	ID     int
}

func (e *NotFoundError) Error() string {
	k := "job"
	if e.Kind == awx.KindWorkflowJob {
		k = "workflow"
	}
	return fmt.Sprintf("server %q: %s %d not found", e.Server, k, e.ID)
}
