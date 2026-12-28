package dao

import (
	"context"
	"net/url"
	"strconv"

	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/model"
)

func (st *Store) Traces(ctx context.Context, q url.Values) (any, error) {
	p, trace := q.Get("project"), q.Get("trace")
	lo, e1 := strconv.ParseInt(q.Get("from"), 10, 64)
	hi, e2 := strconv.ParseInt(q.Get("to"), 10, 64)
	if st.cfg.Projects[p] == nil || e1 != nil || e2 != nil || lo < 0 || hi <= lo || hi-lo > 366*86400000 || len(trace) > 255 || trace != "" && !model.UsableTrace(trace) {
		return nil, model.Invalid("invalid trace query")
	}
	where := "project=? AND at>=? AND at<? AND kind IN ('in','agent','function','out','log','rag','llm','task','wait') AND trace NOT IN ('','[敏感内容已隐藏]')"
	args := []any{p, lo, hi}
	if p == "ZTimer" {
		where += " AND service='ztimer'"
	}
	if trace == "" {
		for _, col := range []string{"user", "agent", "func", "service"} {
			if v := q.Get(col); v != "" {
				where += " AND " + col + "=?"
				args = append(args, v)
			}
		}
		having := " HAVING 1"
		if s := q.Get("status"); s != "" {
			if !wt.ValidStatus(s) {
				return nil, model.Invalid("status")
			}
			having += " AND MAX(" + statusSQL + "=?)"
			args = append(args, s)
		}
		if b := q.Get("business"); b != "" {
			if !wt.ValidBusiness(b) {
				return nil, model.Invalid("business")
			}
			having += " AND MAX(" + businessSQL + "=?)"
			args = append(args, b)
		}
		rows, err := st.db.WithContext(ctx).Raw("SELECT trace,MAX(at),MAX(failed OR level='ERROR'),"+degradedSQL+","+businessErrorSQL+" FROM events WHERE "+where+" GROUP BY trace"+having+" ORDER BY MAX(at) DESC, trace LIMIT 50", args...).Rows()
		if err != nil {
			return nil, model.Failure("trace list failed")
		}
		defer rows.Close()
		type item struct {
			Trace                            string
			At                               int64
			Failed, Degraded, BusinessFailed bool
		}
		list := []item{}
		for rows.Next() {
			var x item
			if rows.Scan(&x.Trace, &x.At, &x.Failed, &x.Degraded, &x.BusinessFailed) != nil {
				return nil, model.Failure("decode failed")
			}
			list = append(list, x)
		}
		if rows.Err() != nil {
			return nil, model.Failure("query interrupted")
		}
		return list, nil
	}
	rows, err := st.db.WithContext(ctx).Raw("SELECT * FROM events WHERE "+where+" AND trace=? AND CAST(trace AS BINARY)=CAST(? AS BINARY) ORDER BY at,id LIMIT ?", append(args, trace, trace, st.cfg.TraceRows+1)...).Rows()
	if err != nil {
		return nil, model.Failure("trace failed")
	}
	defer rows.Close()
	result := []model.Row{}
	truncated := false
	budget := st.cfg.TraceMiB << 20
	for rows.Next() {
		e, err := scanEvent(st.db, rows)
		if err != nil {
			return nil, model.Failure("decode failed")
		}
		budget -= len(e.Message) + len(e.Extra.Payload)
		if len(result) == st.cfg.TraceRows || budget < 0 {
			truncated = true
			break
		}
		result = append(result, e)
	}
	if rows.Err() != nil {
		return nil, model.Failure("query interrupted")
	}
	return map[string]any{"rows": result, "truncated": truncated}, nil
}
