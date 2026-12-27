package main

import (
	"encoding/json"
	"net/http"
	"time"

	wt "watchtower.local/sdk/log"
)

type taskStep struct {
	At int64
	wt.TaskPoint
	Stage, Status, Business, Reason, Trace, Span, Service string
	HTTPStatus                                            int
	Millis                                                float64
}
type taskRun struct {
	Task                              string
	Scheduled                         int64
	Steps                             []taskStep
	Starts                            int
	State, Business                   string
	Delay, Queue, Callback, Writeback *float64
}

// Match queue and start by attempt. A retransmitted start is not a second
// execution. A missing start with evidence of later work is incomplete data.
func (run *taskRun) summarize(now int64) {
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

func taskAnalysis(w http.ResponseWriter, r *http.Request, p string, lo, hi int64) {
	q := r.URL.Query()
	// Filter by the planned time, including plans reported before this window
	// and callbacks reported after it. Keep each occurrence contiguous.
	const scheduled = "CAST(JSON_EXTRACT(extra,'$.Payload.Scheduled') AS UNSIGNED)"
	where := "project=? AND kind='task' AND " + scheduled + ">=? AND " + scheduled + "<?"
	args := []any{p, lo, hi}
	if p == "ZTimer" {
		where += " AND service='ztimer'"
	}
	if task := q.Get("task"); task != "" {
		where += " AND task=?"
		args = append(args, task)
	}
	rows, err := db.QueryContext(r.Context(), "SELECT task,name,value,extra,trace,span,service,failed,at FROM events WHERE "+where+" ORDER BY "+scheduled+" DESC,task,CAST(JSON_EXTRACT(extra,'$.Payload.Occurred') AS UNSIGNED),id LIMIT 5001", args...)
	if err != nil {
		http.Error(w, "task query failed", 500)
		return
	}
	defer rows.Close()
	list := []taskRun{}
	truncated := false
	budget := 16 << 20
	for i := 0; rows.Next(); i++ {
		var id string
		var raw []byte
		var s taskStep
		var x wt.Extra
		var failed bool
		if rows.Scan(&id, &s.Stage, &s.Millis, &raw, &s.Trace, &s.Span, &s.Service, &failed, &s.At) != nil || json.Unmarshal(raw, &x) != nil || json.Unmarshal(x.Payload, &s.TaskPoint) != nil {
			http.Error(w, "task decode failed", 500)
			return
		}
		n := len(list)
		same := n > 0 && list[n-1].Task == id && list[n-1].Scheduled == s.Scheduled
		budget -= len(raw) + len(id) + len(s.Trace) + len(s.Span)
		if i >= 5000 || budget < 0 || (!same && n >= 500) {
			truncated = true
			if same {
				list = list[:n-1]
			}
			break
		}
		if !same {
			list = append(list, taskRun{Task: id, Scheduled: s.Scheduled})
		}
		s.Status, s.Business, s.Reason, s.HTTPStatus = x.Status, x.Business, x.Reason, x.HTTPStatus
		if s.Status == "" {
			s.Status = wt.Success
			if failed {
				s.Status = wt.Failure
			}
		}
		run := &list[len(list)-1]
		run.Steps = append(run.Steps, s)
	}
	if rows.Err() != nil {
		http.Error(w, "task read failed", 500)
		return
	}
	now := time.Now().UnixMilli()
	for i := range list {
		list[i].summarize(now)
	}
	reply(w, map[string]any{"rows": list, "truncated": truncated})
}
