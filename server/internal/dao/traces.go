package dao

import (
	"context"
	"net/url"
	"strconv"

	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/dto"
)

func (st *Store) Traces(ctx context.Context, q url.Values) (any, error) {
	p, trace := q.Get("project"), q.Get("trace")
	lo, e1 := strconv.ParseInt(q.Get("from"), 10, 64)
	hi, e2 := strconv.ParseInt(q.Get("to"), 10, 64)
	if st.cfg.Projects[p] == nil || e1 != nil || e2 != nil || lo < 0 || hi <= lo || hi-lo > 366*86400000 || len(trace) > 255 || trace != "" && !dto.UsableTrace(trace) {
		return nil, dto.Invalid("invalid trace query")
	}
	query := st.events(ctx).Where("project=? AND at>=? AND at<? AND kind IN ('in','agent','function','out','log','rag','llm','task','wait') AND trace NOT IN ('','[敏感内容已隐藏]')", p, lo, hi)
	if p == "ZTimer" {
		query = query.Where("service='ztimer'")
	}
	if trace == "" {
		for _, col := range []string{"user", "agent", "func", "service"} {
			if v := q.Get(col); v != "" {
				query = query.Where(col+"=?", v)
			}
		}

		if s := q.Get("status"); s != "" {
			if !wt.ValidStatus(s) {
				return nil, dto.Invalid("status")
			}
			query = query.Having("MAX("+statusSQL+"=?)", s)
		}
		if b := q.Get("business"); b != "" {
			if !wt.ValidBusiness(b) {
				return nil, dto.Invalid("business")
			}
			query = query.Having("MAX("+businessSQL+"=?)", b)
		}
		rows, err := query.Select("trace,MAX(at),MAX(failed OR level='ERROR')," + degradedSQL + "," + businessErrorSQL).
			Group("trace").Order("MAX(at) DESC, trace").Limit(50).Rows()
		if err != nil {
			return nil, dto.Failure("trace list failed")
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
				return nil, dto.Failure("decode failed")
			}
			list = append(list, x)
		}
		if rows.Err() != nil {
			return nil, dto.Failure("query interrupted")
		}
		return list, nil
	}
	rows, err := query.Where("trace=? AND CAST(trace AS BINARY)=CAST(? AS BINARY)", trace, trace).Order("at,id").Limit(st.cfg.TraceRows + 1).Rows()
	if err != nil {
		return nil, dto.Failure("trace failed")
	}
	defer rows.Close()
	result := []dto.Row{}
	truncated := false
	budget := st.cfg.TraceMiB << 20
	for rows.Next() {
		e, err := scanEvent(st.db, rows)
		if err != nil {
			return nil, dto.Failure("decode failed")
		}
		budget -= len(e.Message) + len(e.Extra.Payload)
		if len(result) == st.cfg.TraceRows || budget < 0 {
			truncated = true
			break
		}
		result = append(result, e)
	}
	if rows.Err() != nil {
		return nil, dto.Failure("query interrupted")
	}
	return map[string]any{"rows": result, "truncated": truncated}, nil
}
