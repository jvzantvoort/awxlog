package awx

import (
	"encoding/json"
	"time"
)

// Named is an {id,name} reference from summary_fields.
type Named struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// SummaryFields holds the related objects AWX embeds in every unified job.
type SummaryFields struct {
	Organization        *Named `json:"organization,omitempty"`
	Project             *Named `json:"project,omitempty"`
	JobTemplate         *Named `json:"job_template,omitempty"`
	WorkflowJobTemplate *Named `json:"workflow_job_template,omitempty"`
	UnifiedJobTemplate  *Named `json:"unified_job_template,omitempty"`
	Inventory           *Named `json:"inventory,omitempty"`
	CreatedBy           *struct {
		ID       int    `json:"id"`
		Username string `json:"username"`
	} `json:"created_by,omitempty"`
	SourceWorkflowJob *struct {
		ID     int    `json:"id"`
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"source_workflow_job,omitempty"`
}

// UnifiedJob is the common shape of jobs, workflow jobs and the other unified
// job kinds (data-model.md Run).
type UnifiedJob struct {
	ID            int           `json:"id"`
	Type          string        `json:"type"`
	Name          string        `json:"name"`
	Status        string        `json:"status"`
	Started       *time.Time    `json:"started"`
	Finished      *time.Time    `json:"finished"`
	Elapsed       float64       `json:"elapsed"`
	LaunchType    string        `json:"launch_type"`
	Limit         string        `json:"limit"`
	ExtraVars     string        `json:"extra_vars"`
	SummaryFields SummaryFields `json:"summary_fields"`
}

// Template returns the template reference appropriate for the run kind.
func (j *UnifiedJob) Template() *Named {
	sf := j.SummaryFields
	switch {
	case sf.JobTemplate != nil:
		return sf.JobTemplate
	case sf.WorkflowJobTemplate != nil:
		return sf.WorkflowJobTemplate
	}
	return sf.UnifiedJobTemplate
}

// ParentWorkflowID returns the source workflow job id, or 0.
func (j *UnifiedJob) ParentWorkflowID() int {
	if j.SummaryFields.SourceWorkflowJob != nil {
		return j.SummaryFields.SourceWorkflowJob.ID
	}
	return 0
}

// LaunchedBy returns the launching user name, if any.
func (j *UnifiedJob) LaunchedBy() string {
	if j.SummaryFields.CreatedBy != nil {
		return j.SummaryFields.CreatedBy.Username
	}
	return ""
}

// WorkflowNode is one node of a workflow job graph (data-model.md WorkflowNode).
type WorkflowNode struct {
	ID                 int    `json:"id"`
	Identifier         string `json:"identifier"`
	WorkflowJob        int    `json:"workflow_job"`
	UnifiedJobTemplate *int   `json:"unified_job_template"`
	Job                *int   `json:"job"`
	SuccessNodes       []int  `json:"success_nodes"`
	FailureNodes       []int  `json:"failure_nodes"`
	AlwaysNodes        []int  `json:"always_nodes"`
	DoNotRun           bool   `json:"do_not_run"`
	SummaryFields      struct {
		Job *struct {
			ID     int    `json:"id"`
			Name   string `json:"name"`
			Type   string `json:"type"`
			Status string `json:"status"`
		} `json:"job,omitempty"`
		UnifiedJobTemplate *Named `json:"unified_job_template,omitempty"`
	} `json:"summary_fields"`
}

// JobID returns the id of the job this node started, or 0.
func (n *WorkflowNode) JobID() int {
	if n.SummaryFields.Job != nil {
		return n.SummaryFields.Job.ID
	}
	if n.Job != nil {
		return *n.Job
	}
	return 0
}

// JobKind returns the unified job type of the started job ("" if none).
func (n *WorkflowNode) JobKind() string {
	if n.SummaryFields.Job != nil {
		return n.SummaryFields.Job.Type
	}
	return ""
}

// HostSummary is one row of job_host_summaries.
type HostSummary struct {
	HostName      string `json:"host_name"`
	OK            int    `json:"ok"`
	Changed       int    `json:"changed"`
	Failures      int    `json:"failures"`
	Dark          int    `json:"dark"`
	Skipped       int    `json:"skipped"`
	Ignored       int    `json:"ignored"`
	Rescued       int    `json:"rescued"`
	Processed     int    `json:"processed"`
	SummaryFields struct {
		Host *Named `json:"host,omitempty"`
	} `json:"summary_fields"`
}

// Host returns the host name.
func (h *HostSummary) Host() string {
	if h.HostName != "" {
		return h.HostName
	}
	if h.SummaryFields.Host != nil {
		return h.SummaryFields.Host.Name
	}
	return ""
}

// Event is the decoded subset of a job event used for summaries.
type Event struct {
	Counter   int    `json:"counter"`
	Event     string `json:"event"`
	HostName  string `json:"host_name"`
	Task      string `json:"task"`
	Play      string `json:"play"`
	Role      string `json:"role"`
	Failed    bool   `json:"failed"`
	EventData struct {
		IgnoreErrors bool `json:"ignore_errors"`
		Res          struct {
			Msg json.RawMessage `json:"msg"`
		} `json:"res"`
	} `json:"event_data"`
}
