package fetch

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"

	"github.com/jvzantvoort/awxlog/internal/awx"
	"github.com/jvzantvoort/awxlog/internal/layout"
	"github.com/jvzantvoort/awxlog/internal/store"
	"github.com/jvzantvoort/awxlog/internal/summary"
	"github.com/jvzantvoort/awxlog/internal/version"
)

// workflow downloads workflow wfID into wfDir; its child jobs go to
// <top>/<job_id>/ and nested workflows to <top>/<nested_id>/ (data-model.md
// WorkflowNode). The workflow token is removed only when the workflow is
// final and every child folder is complete (data-model.md TokenFile).
func (f *Fetcher) workflow(ctx context.Context, top, wfDir string, wfID, topID, parentWF int, isTop bool) result {
	if !isTop && store.Decide(wfDir, f.opt.Force) == store.Reused {
		if s, err := summary.Read(wfDir); err == nil {
			return result{status: s.Status, complete: true}
		}
	}
	if err := os.MkdirAll(wfDir, 0o755); err != nil {
		return result{err: err}
	}
	if err := store.WritePending(wfDir, store.Token{Status: "unknown", Reason: store.ReasonInterrupted, ToolVersion: version.Version}); err != nil {
		return result{err: err}
	}
	wf, raw, err := f.c.GetRun(ctx, awx.KindWorkflowJob, wfID)
	if err != nil {
		return f.abort(ctx, wfDir, "unknown", []string{TargetWorkflow}, err)
	}
	var present, missing []string
	if err := writeJSON(filepath.Join(wfDir, TargetWorkflow), json.RawMessage(raw)); err != nil {
		missing = append(missing, TargetWorkflow)
	} else {
		present = append(present, TargetWorkflow)
	}
	nodes, rawNodes, err := f.c.WorkflowNodes(ctx, wfID)
	if err == nil {
		err = writeJSON(filepath.Join(wfDir, TargetNodes), rawNodes)
	}
	if err != nil {
		missing = append(missing, TargetNodes)
	} else {
		present = append(present, TargetNodes)
	}

	sum := summary.New(f.server(), &wf, topID, parentWF, version.Version)
	sum.Children = []summary.Child{}
	childrenComplete := true
	for _, n := range nodes {
		if ctx.Err() != nil {
			return result{status: wf.Status, err: errInterrupted}
		}
		ch := summary.Child{NodeID: n.ID, Status: "not_run"}
		if n.SummaryFields.UnifiedJobTemplate != nil {
			nm := n.SummaryFields.UnifiedJobTemplate.Name
			ch.Name = &nm
		}
		jobID, kind := n.JobID(), n.JobKind()
		if jobID == 0 || kind == "" {
			sum.Children = append(sum.Children, ch)
			continue
		}
		ch.JobID, ch.Kind = &jobID, &kind
		if n.SummaryFields.Job != nil {
			ch.Status = n.SummaryFields.Job.Status
		}
		childDir := layout.RunDir(top, jobID)
		var res result
		if kind == awx.KindWorkflowJob {
			res = f.workflow(ctx, top, childDir, jobID, topID, wfID, false)
		} else {
			res = f.run(ctx, childDir, kind, jobID, topID, wfID, false)
		}
		if res.status != "" {
			ch.Status = res.status
		}
		if rel, err := filepath.Rel(wfDir, childDir); err == nil {
			r := filepath.ToSlash(rel)
			ch.Path = &r
		}
		if s, err := summary.Read(childDir); err == nil && s.Project != nil {
			ch.Project = s.Project
		}
		if res.err != nil {
			if res.err == errInterrupted {
				return result{status: wf.Status, err: errInterrupted}
			}
			f.log.Warn("child run failed", "server", f.c.Name, "workflow", wfID, "id", jobID, "error", res.err.Error())
			missing = append(missing, "child:"+strconv.Itoa(jobID))
		}
		if !res.complete {
			childrenComplete = false
		}
		sum.Children = append(sum.Children, ch)
	}

	sum.SetTargets(present, missing)
	if err := sum.Write(wfDir, writeJSON); err != nil {
		missing = append(missing, summary.FileName)
	}
	status := wf.Status
	if !childrenComplete && len(missing) == 0 && awx.IsFinal(status) {
		// final workflow whose children are still pending: keep the token
		tok := store.Token{Status: status, Reason: store.ReasonIncomplete, Missing: []string{"children"}, ToolVersion: version.Version}
		if err := store.WritePending(wfDir, tok); err != nil {
			return result{status: status, err: err}
		}
		return result{status: status}
	}
	res := f.finish(wfDir, status, missing)
	if len(missing) > 0 && res.err == nil {
		res.missing = missing
	}
	return res
}
