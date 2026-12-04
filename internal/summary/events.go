package summary

import (
	"encoding/json"
	"unicode/utf8"

	"github.com/jvzantvoort/awxlog/internal/awx"
)

// MaxMsg bounds FailedTask.msg (contracts/summary.schema.json).
const MaxMsg = 500

// Aggregator collects failed tasks while events stream to disk (R11, R12).
type Aggregator struct {
	tasks []FailedTask
}

// Observe inspects one event.
func (a *Aggregator) Observe(ev awx.Event) {
	switch ev.Event {
	case "runner_on_failed", "runner_item_on_failed":
		if ev.EventData.IgnoreErrors {
			return
		}
	case "runner_on_unreachable":
	default:
		return
	}
	a.tasks = append(a.tasks, FailedTask{
		Host: ev.HostName, Task: ev.Task, Play: strp(ev.Play), Role: strp(ev.Role),
		Event: ev.Event, Msg: msgString(ev.EventData.Res.Msg),
	})
}

// FailedTasks returns what was collected (never nil).
func (a *Aggregator) FailedTasks() []FailedTask {
	if a.tasks == nil {
		return []FailedTask{}
	}
	return a.tasks
}

func msgString(raw json.RawMessage) *string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		s = string(raw)
	}
	if utf8.RuneCountInString(s) > MaxMsg {
		r := []rune(s)
		s = string(r[:MaxMsg])
	}
	return &s
}
