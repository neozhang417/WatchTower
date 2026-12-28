package model

import (
	wt "watchtower.local/sdk/log"
)

type TaskStep struct {
	At int64
	wt.TaskPoint
	Stage, Status, Business, Reason, Trace, Span, Service string
	HTTPStatus                                            int
	Millis                                                float64
}
type TaskRun struct {
	Task                              string
	Scheduled                         int64
	Steps                             []TaskStep
	Starts                            int
	State, Business                   string
	Delay, Queue, Callback, Writeback *float64
}

// Match queue and start by attempt. A retransmitted start is not a second
// execution. A missing start with evidence of later work is incomplete data.
func (run *TaskRun) Summarize(now int64) {
	queued := map[string]int64{}
	started := map[string]bool{}
	var first string
	var deadline int64
	var skipped, later, finished, failed bool
	for _, s := range run.Steps {
		if s.Status == wt.Timeout || s.Status == wt.Failure {
			failed = true
		}
		switch s.Stage {
		case "planned":
			deadline = s.Scheduled + s.GraceMillis
		case "skipped":
			skipped = true
		case "queued":
			queued[s.Attempt] = s.Occurred
		case "started":
			if !started[s.Attempt] {
				started[s.Attempt] = true
				if first == "" {
					first = s.Attempt
					run.Delay = wt.Millis(float64(s.Occurred - s.Scheduled))
					if at, ok := queued[first]; ok {
						run.Queue = wt.Millis(float64(s.Occurred - at))
					}
				}
			}
		case "callback", "writeback", "finished":
			later = true
			if s.Stage == "finished" {
				finished = true
				if s.Business != "" {
					if run.Business != "" && run.Business != s.Business {
						run.Business = "MIXED"
					} else {
						run.Business = s.Business
					}
				}
			}
			if first != "" && s.Attempt == first {
				if s.Stage == "callback" {
					run.Callback = wt.Millis(s.Millis)
				}
				if s.Stage == "writeback" {
					run.Writeback = wt.Millis(s.Millis)
				}
			}
		}
	}
	run.Starts = len(started)
	switch {
	case run.Starts > 1:
		run.State = "duplicate"
	case skipped && run.Starts == 0:
		run.State = "skipped"
	case later && run.Starts == 0:
		run.State = "incomplete"
	case run.Starts == 0 && deadline > 0 && now >= deadline:
		run.State = "missing"
	case failed:
		run.State = "failed"
	case finished:
		run.State = "finished"
	case run.Starts > 0:
		run.State = "running"
	case deadline > 0:
		run.State = "pending"
	default:
		run.State = "unknown"
	}
}
