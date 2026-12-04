package store

import "path/filepath"

// Outcome of handling one run (data-model.md RequestReport.runs[].outcome).
type Outcome string

// Outcomes.
const (
	Downloaded Outcome = "downloaded"
	Refreshed  Outcome = "refreshed"
	Reused     Outcome = "reused"
	Pending    Outcome = "pending"
	Failed     Outcome = "failed"
	Locked     Outcome = "locked"
)

// MarkerFile is the file whose presence means "this folder was written" (the
// summary is written last before the token is removed).
const MarkerFile = "summary.json"

// Decide implements R10 for one folder:
// token present -> Refreshed; complete (summary, no token) -> Reused unless
// force; otherwise Downloaded.
func Decide(dir string, force bool) Outcome {
	switch {
	case HasPending(dir):
		return Refreshed
	case Exists(filepath.Join(dir, MarkerFile)):
		if force {
			return Refreshed
		}
		return Reused
	}
	return Downloaded
}
