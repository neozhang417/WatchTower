package dao

import (
	"context"
	"net/url"
	"strconv"

	"watchtower.local/server/internal/dto"
)

func (st *Store) Analysis(ctx context.Context, q url.Values) (any, error) {
	p, k := q.Get("project"), q.Get("kind")
	lo, e1 := strconv.ParseInt(q.Get("from"), 10, 64)
	hi, e2 := strconv.ParseInt(q.Get("to"), 10, 64)
	if st.cfg.Projects[p] == nil || e1 != nil || e2 != nil || lo < 0 || hi <= lo || hi-lo > 366*86400000 {
		return nil, dto.Invalid("invalid scope")
	}
	if k == "task" {
		return st.tasks(ctx, q, p, lo, hi)
	}
	query := st.events(ctx).Where("project=? AND at>=? AND at<?", p, lo, hi)
	if p == "ZTimer" {
		query = query.Where("service='ztimer'")
	}
	for _, col := range []string{"user", "agent", "name", "service", "trace"} {
		if v := q.Get(col); v != "" {
			query = query.Where(col+"=?", v)
		}
	}
	session := "JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Session'))"
	if v := q.Get("session"); v != "" {
		query = query.Where(session+"=?", v)
	}
	if k == "sessions" {
		rows, err := query.Select(session + ",CAST(COALESCE(JSON_EXTRACT(extra,'$.Round'),0) AS UNSIGNED), trace, MIN(at),MAX(at),MAX(failed OR level='ERROR'),COUNT(*)," + degradedSQL + "," + businessErrorSQL).
			Where("trace<>'' AND " + session + "<>''").
			Group("1,2,3").Order("5 DESC").Limit(501).Rows()
		if err != nil {
			return nil, dto.Failure("sessions failed")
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
				return nil, dto.Failure("decode failed")
			}
			list = append(list, x)
		}
		if rows.Err() != nil {
			return nil, dto.Failure("read failed")
		}
		return map[string]any{"rows": list[:min(500, len(list))], "truncated": len(list) > 500}, nil
	}
	if k != "llm" && k != "rag" && k != "wait" && k != "runtime" {
		return nil, dto.Invalid("bad kind")
	}
	limit := st.cfg.AnalysisRows
	if k == "runtime" {
		limit = 20000
		k = "resource"
		query = query.Where("service<>'WSL'")
	}
	rows, err := query.Where("kind=?", k).Order("at DESC,id DESC").Limit(limit + 1).Rows()
	if err != nil {
		return nil, dto.Failure("analysis failed")
	}
	defer rows.Close()
	list := []dto.Row{}
	limited := false
	budget := 16 << 20
	for rows.Next() {
		e, err := scanEvent(st.db, rows)
		if err != nil {
			return nil, dto.Failure("decode failed")
		}
		budget -= len(e.Extra.Payload) + len(e.Message)
		if len(list) >= limit || budget < 0 {
			limited = true
			break
		}
		list = append(list, e)
	}
	if rows.Err() != nil {
		return nil, dto.Failure("read failed")
	}
	return map[string]any{"rows": list, "truncated": limited}, nil
}
