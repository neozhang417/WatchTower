package mysql

import (
	"context"
	"encoding/json"
	"net/url"
	"time"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/model"
)

func (st *Store) tasks(ctx context.Context, q url.Values, p string, lo, hi int64) (any, error) {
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
	rows, err := st.db.WithContext(ctx).Raw("SELECT task,name,value,extra,trace,span,service,failed,at FROM events WHERE "+where+" ORDER BY "+scheduled+" DESC,task,CAST(JSON_EXTRACT(extra,'$.Payload.Occurred') AS UNSIGNED),id LIMIT 5001", args...).Rows()
	if err != nil {
		return nil, model.Failure("task query failed")
	}
	defer rows.Close()
	list := []model.TaskRun{}
	truncated := false
	budget := 16 << 20
	for i := 0; rows.Next(); i++ {
		var id string
		var raw []byte
		var s model.TaskStep
		var x wt.Extra
		var failed bool
		if rows.Scan(&id, &s.Stage, &s.Millis, &raw, &s.Trace, &s.Span, &s.Service, &failed, &s.At) != nil || json.Unmarshal(raw, &x) != nil || json.Unmarshal(x.Payload, &s.TaskPoint) != nil {
			return nil, model.Failure("task decode failed")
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
			list = append(list, model.TaskRun{Task: id, Scheduled: s.Scheduled})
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
		return nil, model.Failure("task read failed")
	}
	now := time.Now().UnixMilli()
	for i := range list {
		list[i].Summarize(now)
	}
	return map[string]any{"rows": list, "truncated": truncated}, nil
}
