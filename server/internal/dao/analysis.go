package dao

import (
	"context"
	"net/url"
	"strconv"

	"watchtower.local/server/internal/model"
)

func (st *Store) Analysis(ctx context.Context, q url.Values) (any, error) {
	p, k := q.Get("project"), q.Get("kind")
	lo, e1 := strconv.ParseInt(q.Get("from"), 10, 64)
	hi, e2 := strconv.ParseInt(q.Get("to"), 10, 64)
	if st.cfg.Projects[p] == nil || e1 != nil || e2 != nil || lo < 0 || hi <= lo || hi-lo > 366*86400000 {
		return nil, model.Invalid("invalid scope")
	}
	if k == "task" {
		return st.tasks(ctx, q, p, lo, hi)
	}
	where := "project=? AND at>=? AND at<?"
	args := []any{p, lo, hi}
	if p == "ZTimer" {
		where += " AND service='ztimer'"
	}
	for _, col := range []string{"user", "agent", "name", "service", "trace"} {
		if v := q.Get(col); v != "" {
			where += " AND " + col + "=?"
			args = append(args, v)
		}
	}
	session := "JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Session'))"
	if v := q.Get("session"); v != "" {
		where += " AND " + session + "=?"
		args = append(args, v)
	}
	if k == "sessions" {
		rows, err := st.db.WithContext(ctx).Raw("SELECT "+session+",CAST(COALESCE(JSON_EXTRACT(extra,'$.Round'),0) AS UNSIGNED), trace, MIN(at),MAX(at),MAX(failed OR level='ERROR'),COUNT(*),"+degradedSQL+","+businessErrorSQL+" FROM events WHERE "+where+" AND trace<>'' AND "+session+"<>'' GROUP BY 1,2,3 ORDER BY 5 DESC LIMIT 501", args...).Rows()
		if err != nil {
			return nil, model.Failure("sessions failed")
		}
		defer rows.Close()
		type turn struct {
			Session, Trace                   string
			Round, Start, End, Count         int64
			Failed, Degraded, BusinessFailed bool
		}
		list := []turn{}
		for rows.Next() {
			var x turn
			if rows.Scan(&x.Session, &x.Round, &x.Trace, &x.Start, &x.End, &x.Failed, &x.Count, &x.Degraded, &x.BusinessFailed) != nil {
				return nil, model.Failure("decode failed")
			}
			list = append(list, x)
		}
		if rows.Err() != nil {
			return nil, model.Failure("read failed")
		}
		return map[string]any{"rows": list[:min(500, len(list))], "truncated": len(list) > 500}, nil
	}
	if k != "llm" && k != "rag" && k != "wait" && k != "runtime" {
		return nil, model.Invalid("bad kind")
	}
	limit := st.cfg.AnalysisRows
	if k == "runtime" {
		limit = 20000
		k = "resource"
		where += " AND service<>'WSL'"
	}
	rows, err := st.db.WithContext(ctx).Raw("SELECT * FROM events WHERE "+where+" AND kind=? ORDER BY at DESC,id DESC LIMIT ?", append(args, k, limit+1)...).Rows()
	if err != nil {
		return nil, model.Failure("analysis failed")
	}
	defer rows.Close()
	list := []model.Row{}
	limited := false
	budget := 16 << 20
	for rows.Next() {
		e, err := scanEvent(st.db, rows)
		if err != nil {
			return nil, model.Failure("decode failed")
		}
		budget -= len(e.Extra.Payload) + len(e.Message)
		if len(list) >= limit || budget < 0 {
			limited = true
			break
		}
		list = append(list, e)
	}
	if rows.Err() != nil {
		return nil, model.Failure("read failed")
	}
	return map[string]any{"rows": list, "truncated": limited}, nil
}
