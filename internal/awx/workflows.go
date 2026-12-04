package awx

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// WorkflowNodes returns the nodes of a workflow job (and their raw JSON).
func (c *Client) WorkflowNodes(ctx context.Context, id int) ([]WorkflowNode, []json.RawMessage, error) {
	var out []WorkflowNode
	var raws []json.RawMessage
	err := Paginate(ctx, c, fmt.Sprintf("workflow_jobs/%d/workflow_nodes/", id), url.Values{"order_by": {"id"}},
		func(raw json.RawMessage, n WorkflowNode) error {
			out = append(out, n)
			raws = append(raws, raw)
			return nil
		})
	return out, raws, err
}

// ParentWorkflowOf returns the workflow job that started run j, or 0 (R7).
// It uses summary_fields.source_workflow_job and falls back to
// workflow_job_nodes/?job=<id> for runs launched by a workflow.
func (c *Client) ParentWorkflowOf(ctx context.Context, j *UnifiedJob) (int, error) {
	if pid := j.ParentWorkflowID(); pid != 0 {
		return pid, nil
	}
	if j.LaunchType != "workflow" {
		return 0, nil
	}
	parent := 0
	err := Paginate(ctx, c, "workflow_job_nodes/", url.Values{"job": {strconv.Itoa(j.ID)}}, func(_ json.RawMessage, n WorkflowNode) error {
		parent = n.WorkflowJob
		return ErrStop
	})
	return parent, err
}
