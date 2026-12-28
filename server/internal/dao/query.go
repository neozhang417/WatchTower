package dao

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/model"
)

// Search streams matching rows within one consistent snapshot. Only the log
// query paginates in SQL; aggregate views need every row for exact percentiles.
func (st *Store) Search(ctx context.Context, in dto.Search, visit func(model.Row)) (*dto.Snapshot, error) {
	p, k, q := in.Project, in.Kind, in.Params
	lo, hi, step, offset := in.From, in.To, in.Step, in.Offset
	// Never pass a URL value to GORM Order, Table, Select or a SQL fragment.
	switch q.Get("order") {
	case "", "asc", "desc":
	default:
		return nil, model.Invalid("invalid order")
	}
	scope := "project=? AND kind=?"
	if p == "ZTimer" {
		scope += " AND service IN ('ztimer','WSL')"
	}
	where := scope
	args := []any{p, k}
	for _, col := range []string{"service", "name", "level", "agent", "func", "user", "task", "resource", "code", "trace", "span", "parent"} {
		if v := q.Get(col); v != "" {
			where += " AND " + col + "=?"
			args = append(args, v)
		}
	}
	if s := q.Get("status"); s != "" {
		where += " AND " + statusSQL + "=?"
		args = append(args, s)
	}
	if b := q.Get("business"); b != "" {
		where += " AND " + businessSQL + "=?"
		args = append(args, b)
	}
	if raw := q.Get("expr"); raw != "" {
		clause, params, err := Expression(raw)
		if err != nil {
			return nil, model.Invalid("invalid expression")
		}
		where += " AND (" + clause + ")"
		args = append(args, params...)
	}
	if raw := q.Get("points"); raw != "" {
		points := strings.Split(raw, ",")
		if len(points) > 64 {
			return nil, model.Invalid("too many points")
		}
		where += " AND name IN (" + strings.TrimSuffix(strings.Repeat("?,", len(points)), ",") + ")"
		for _, point := range points {
			args = append(args, strings.TrimSpace(point))
		}
	}
	for key, values := range q {
		if strings.HasPrefix(key, "tag.") && len(values) > 0 {
			if !wt.ValidTag(key[4:]) {
				return nil, model.Invalid("invalid tag")
			}
			path := "$.Tags." + key[4:]
			where += " AND JSON_UNQUOTE(JSON_EXTRACT(extra,?))=?"
			args = append(args, path, values[0])
		}
	}
	if v := q.Get("q"); v != "" {
		where += " AND (instr(lower(message),lower(?))>0 OR instr(lower(JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Payload'))),lower(?))>0)"
		args = append(args, v, v)
	}
	for _, v := range strings.Split(q.Get("exclude"), ",") {
		if v != "" {
			where += " AND code<>?"
			args = append(args, strings.TrimSpace(v))
		}
	}
	if q.Get("failed") == "1" {
		where += " AND failed=1"
	}
	// Keep total, latest matching timestamp and page contents on one snapshot.
	key := st.summaries.newKey(q)
	tx := st.db.WithContext(ctx).Begin(&sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if tx.Error != nil {
		return nil, model.Busy("database unavailable")
	}
	defer tx.Rollback()
	var ceiling int64
	if raw := q.Get("ceiling"); raw != "" {
		var parseErr error
		ceiling, parseErr = strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || ceiling < 0 {
			return nil, model.Invalid("invalid ceiling")
		}
	} else if err := tx.Raw("SELECT COALESCE(MAX(id),0) FROM events").Row().Scan(&ceiling); err != nil {
		return nil, model.Failure("snapshot failed")
	}
	where += " AND id<=?"
	args = append(args, ceiling)
	var latest int64
	if err := tx.Raw("SELECT COALESCE((SELECT at FROM events WHERE "+where+" ORDER BY at DESC,id DESC LIMIT 1),0)", args...).Row().Scan(&latest); err != nil {
		return nil, model.Failure("latest query failed")
	}
	where += " AND at>=? AND at<?"
	args = append(args, lo, hi)
	var err error
	var summary dto.LogSummary
	sql := "SELECT * FROM events WHERE " + where + " ORDER BY at DESC,id DESC"
	if k == "log" {
		if q.Get("order") == "asc" {
			sql = "SELECT * FROM events WHERE " + where + " ORDER BY at ASC,id ASC"
		}
		key.ceiling = ceiling
		summary, err = st.summaries.read(key, ctx, tx, where, args, lo, hi, step)
		if err != nil {
			return nil, model.Failure("summary failed")
		}

		if offset >= int64(summary.Count) {
			sql += " LIMIT 0"
		} else if offset >= 10*int64(st.cfg.PageSize) {
			order, reverse := " DESC", " ASC"
			if q.Get("order") == "asc" {
				order, reverse = reverse, order
			}
			scan := order
			limit := min(int64(st.cfg.PageSize), int64(summary.Count)-offset)
			if tail := int64(summary.Count) - offset - limit; tail < offset {
				offset, scan = tail, reverse
			}
			sql = "SELECT e.* FROM (SELECT id FROM events WHERE " + where + " ORDER BY at" + scan + ",id" + scan + " LIMIT ? OFFSET ?) page_ids JOIN events e ON e.id=page_ids.id ORDER BY e.at" + order + ",e.id" + order
			args = append(args, limit, offset)
		} else {
			sql += " LIMIT ? OFFSET ?"
			args = append(args, st.cfg.PageSize, offset)
		}
	}
	res, err := tx.Raw(sql, args...).Rows()
	if err != nil {
		return nil, model.Failure("query failed")
	}
	defer res.Close()
	for res.Next() {
		e, err := scanEvent(st.db, res)
		if err != nil {
			return nil, model.Failure("decode failed")
		}
		visit(e)
	}
	if res.Err() != nil {
		return nil, model.Failure("query interrupted")
	}
	if err := tx.Commit().Error; err != nil {
		return nil, model.Failure("read interrupted")
	}
	return &dto.Snapshot{Ceiling: ceiling, Latest: latest, Summary: summary}, nil
}
