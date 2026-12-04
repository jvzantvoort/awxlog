package awx

import "testing"

func TestIsFinal(t *testing.T) {
	for s, want := range map[string]bool{
		"successful": true, "failed": true, "error": true, "canceled": true,
		"new": false, "pending": false, "waiting": false, "running": false, "": false,
	} {
		if IsFinal(s) != want {
			t.Errorf("IsFinal(%q) = %v", s, !want)
		}
	}
}

func TestKinds(t *testing.T) {
	for _, k := range Kinds() {
		if !ValidKind(k) {
			t.Errorf("%s not valid", k)
		}
	}
	if ValidKind("tower_job") {
		t.Error("unknown kind accepted")
	}
	if !HasEvents(KindJob) || HasEvents(KindWorkflowJob) || !HasHostSummaries(KindJob) || HasHostSummaries(KindAdHocCommand) {
		t.Error("kind capabilities wrong")
	}
}
