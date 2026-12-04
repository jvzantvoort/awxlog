package resolve

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/jvzantvoort/awxlog/internal/awx"
)

// Filters narrow a window query (contracts/cli.md `update`).
type Filters struct {
	Orgs      []string
	Projects  []string
	Templates []string
	Statuses  []string
}

// Query is one window request.
type Query struct {
	Since, Until time.Time
	By           string // "started" or "finished"
	Types        []string
	Filters      Filters
}

// ListInWindow returns every unified job of the requested types whose
// started (or finished) time lies in [Since, Until).
func ListInWindow(ctx context.Context, c *awx.Client, q Query) ([]awx.UnifiedJob, error) {
	by := q.By
	if by == "" {
		by = "started"
	}
	types := q.Types
	if len(types) == 0 {
		types = []string{awx.KindJob, awx.KindWorkflowJob}
	}
	// AWX maps `type` on unified_jobs to the polymorphic model and accepts a
	// comma-separated list; `type__in` is silently ignored and matches nothing.
	v := url.Values{
		"type":       {strings.Join(types, ",")},
		by + "__gte": {q.Since.UTC().Format(time.RFC3339)},
		by + "__lt":  {q.Until.UTC().Format(time.RFC3339)},
		"order_by":   {"id"},
	}
	if len(q.Filters.Statuses) > 0 {
		v.Set("status__in", strings.Join(q.Filters.Statuses, ","))
	}
	var out []awx.UnifiedJob
	err := awx.Paginate(ctx, c, "unified_jobs/", v, func(_ json.RawMessage, j awx.UnifiedJob) error {
		out = append(out, j)
		return nil
	})
	return out, err
}
