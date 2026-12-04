package resolve

import (
	"context"
	"slices"
	"sort"
	"strings"

	"github.com/jvzantvoort/awxlog/internal/awx"
)

func matchAny(val string, want []string) bool {
	if len(want) == 0 {
		return true
	}
	for _, w := range want {
		if strings.EqualFold(val, w) {
			return true
		}
	}
	return false
}

func name(n *awx.Named) string {
	if n == nil {
		return ""
	}
	return n.Name
}

// itemMatches applies the --project filter to a matched run: a workflow is
// kept when any of its matched children matches (contracts/cli.md).
func itemMatches(j *awx.UnifiedJob, f Filters) bool {
	if len(f.Projects) == 0 {
		return true
	}
	return j.SummaryFields.Project != nil && matchAny(j.SummaryFields.Project.Name, f.Projects)
}

// topMatches applies org/template/status filters to the top-level run, falling
// back to the matched item's organisation when the workflow has none.
func topMatches(top, item *awx.UnifiedJob, f Filters) bool {
	org := name(top.SummaryFields.Organization)
	if org == "" {
		org = name(item.SummaryFields.Organization)
	}
	return matchAny(org, f.Orgs) && matchAny(name(top.Template()), f.Templates) && matchAny(top.Status, f.Statuses)
}

// Dedupe maps every matched run to its top-level run and returns each
// top-level run once, ordered by id (R7). Children of a workflow are never
// returned on their own. Resolution errors are reported per item.
func Dedupe(ctx context.Context, r *Resolver, items []awx.UnifiedJob, f Filters) ([]TopLevelRun, []ItemError) {
	seen := map[int]bool{}
	var out []TopLevelRun
	var errs []ItemError
	statusOnTop := Filters{Orgs: f.Orgs, Templates: f.Templates, Statuses: f.Statuses}
	for i := range items {
		it := items[i]
		if !itemMatches(&it, f) {
			continue
		}
		t, err := r.Top(ctx, it)
		if err != nil {
			errs = append(errs, ItemError{ID: it.ID, Kind: it.Type, Err: err})
			continue
		}
		if seen[t.Run.ID] || !topMatches(&t.Run, &it, statusOnTop) {
			continue
		}
		seen[t.Run.ID] = true
		t.Requested = nil
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Run.ID < out[j].Run.ID })
	return slices.Clip(out), errs
}

// ItemError is a matched run whose top-level run could not be resolved.
type ItemError struct {
	ID   int
	Kind string
	Err  error
}
