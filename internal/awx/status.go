package awx

// Unified job kinds (data-model.md Run.kind).
const (
	KindJob             = "job"
	KindWorkflowJob     = "workflow_job"
	KindAdHocCommand    = "ad_hoc_command"
	KindProjectUpdate   = "project_update"
	KindInventoryUpdate = "inventory_update"
	KindSystemJob       = "system_job"
)

// kindInfo maps a kind to its API collection and event sub-resource (R6).
type kindInfo struct {
	collection   string
	events       string // "" = no events
	hostSummary  bool
	hasExtraVars bool
}

var kinds = map[string]kindInfo{
	KindJob:             {"jobs", "job_events", true, true},
	KindWorkflowJob:     {"workflow_jobs", "", false, true},
	KindAdHocCommand:    {"ad_hoc_commands", "events", false, true},
	KindProjectUpdate:   {"project_updates", "events", false, false},
	KindInventoryUpdate: {"inventory_updates", "events", false, false},
	KindSystemJob:       {"system_jobs", "events", false, true},
}

// ValidKind reports whether k is a supported unified job kind.
func ValidKind(k string) bool { _, ok := kinds[k]; return ok }

// Kinds returns all supported kinds.
func Kinds() []string {
	return []string{KindJob, KindWorkflowJob, KindAdHocCommand, KindProjectUpdate, KindInventoryUpdate, KindSystemJob}
}

// HasEvents reports whether the kind exposes an event stream.
func HasEvents(k string) bool { return kinds[k].events != "" }

// HasHostSummaries reports whether the kind exposes host summaries.
func HasHostSummaries(k string) bool { return kinds[k].hostSummary }

// HasExtraVars reports whether the kind carries extra_vars.
func HasExtraVars(k string) bool { return kinds[k].hasExtraVars }

// IsFinal implements data-model.md Run.status classification.
func IsFinal(status string) bool {
	switch status {
	case "successful", "failed", "error", "canceled":
		return true
	}
	return false
}
