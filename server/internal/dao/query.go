package dao

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"gorm.io/gorm"

	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/entity"
)

// Search streams matching rows within one consistent snapshot. Only the log
// query paginates in SQL; aggregate views need every row for exact percentiles.
func (st *Store) Search(ctx context.Context, in dto.Search, visit func(dto.Row)) (*dto.Snapshot, error) {
	p, k, q := in.Project, in.Kind, in.Params
	lo, hi, step, offset := in.From, in.To, in.Step, in.Offset
	// Never pass a URL value to GORM Order, Table, Select or a SQL fragment.
	switch q.Get("order") {
	case "", "asc", "desc":
	default:
		return nil, dto.Invalid("invalid order")
	}
	// Keep total, latest matching timestamp and page contents on one snapshot.
	key := st.summaries.newKey(q)
	tx := st.db.WithContext(ctx).Begin(&sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if tx.Error != nil {
		return nil, dto.Busy("database unavailable")
	}
	defer tx.Rollback()
	query := tx.Model(&entity.Event{}).Where("project=? AND kind=?", p, k)
	if p == "ZTimer" {
		query = query.Where("service IN ('ztimer','WSL')")
	}
	for _, col := range []string{"service", "name", "level", "agent", "func", "user", "task", "resource", "code", "trace", "span", "parent"} {
		if v := q.Get(col); v != "" {
			query = query.Where(col+"=?", v)
		}
	}
	if s := q.Get("status"); s != "" {
		query = query.Where(statusSQL+"=?", s)
	}
	if b := q.Get("business"); b != "" {
		query = query.Where(businessSQL+"=?", b)
	}
	if raw := q.Get("expr"); raw != "" {
		clause, params, err := Expression(raw)
		if err != nil {
			return nil, dto.Invalid("invalid expression")
		}
		query = query.Where("("+clause+")", params...)
	}
	if raw := q.Get("points"); raw != "" {
		points := strings.Split(raw, ",")
		if len(points) > 64 {
			return nil, dto.Invalid("too many points")
		}
		for i := range points {
			points[i] = strings.TrimSpace(points[i])
		}
		query = query.Where("name IN ?", points)
	}
	for key, values := range q {
		if strings.HasPrefix(key, "tag.") && len(values) > 0 {
			if !wt.ValidTag(key[4:]) {
				return nil, dto.Invalid("invalid tag")
			}
			path := "$.Tags." + key[4:]
			query = query.Where("JSON_UNQUOTE(JSON_EXTRACT(extra,?))=?", path, values[0])
		}
	}
	if v := q.Get("q"); v != "" {
		query = query.Where("(instr(lower(message),lower(?))>0 OR instr(lower(JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Payload'))),lower(?))>0)", v, v)
	}
	for _, v := range strings.Split(q.Get("exclude"), ",") {
		if v != "" {
			query = query.Where("code<>?", strings.TrimSpace(v))
		}
	}
	if q.Get("failed") == "1" {
		query = query.Where("failed=1")
	}
	var ceiling int64
	if raw := q.Get("ceiling"); raw != "" {
		var parseErr error
		ceiling, parseErr = strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || ceiling < 0 {
			return nil, dto.Invalid("invalid ceiling")
		}
	} else if err := tx.Model(&entity.Event{}).Select("COALESCE(MAX(id),0)").Row().Scan(&ceiling); err != nil {
		return nil, dto.Failure("snapshot failed")
	}
	// Each consumer gets an independent statement in the same read transaction.
	base := query.Where("id<=?", ceiling).Session(&gorm.Session{})
	var latest int64
	if err := base.Select("at").Order("at DESC,id DESC").Limit(1).Row().Scan(&latest); err != nil && err != sql.ErrNoRows {
		return nil, dto.Failure("latest query failed")
	}
	window := base.Where("at>=? AND at<?", lo, hi).Session(&gorm.Session{})
	order, reverse := " DESC", " ASC"
	if k == "log" && q.Get("order") == "asc" {
		order, reverse = reverse, order
	}
	page := window.Order("at" + order + ",id" + order)
	var summary dto.LogSummary
	if k == "log" {
		var err error
		key.ceiling = ceiling
		summary, err = st.summaries.read(key, window, lo, hi, step)
		if err != nil {
			return nil, dto.Failure("summary failed")
		}
		if offset >= int64(summary.Count) {
			page = page.Limit(0)
		} else if offset >= 10*int64(st.cfg.PageSize) {
			scan := order
			limit := min(int64(st.cfg.PageSize), int64(summary.Count)-offset)
			if tail := int64(summary.Count) - offset - limit; tail < offset {
				offset, scan = tail, reverse
			}
			ids := window.Select("id").Order("at" + scan + ",id" + scan).Limit(int(limit)).Offset(int(offset))
			page = tx.Table("(?) AS page_ids", ids).Select("e.*").
				Joins("JOIN events e ON e.id=page_ids.id").Order("e.at" + order + ",e.id" + order)
		} else {
			page = page.Limit(st.cfg.PageSize).Offset(int(offset))
		}
	}
	res, err := page.Rows()
	if err != nil {
		return nil, dto.Failure("query failed")
	}
	defer res.Close()
	for res.Next() {
		e, err := scanEvent(st.db, res)
		if err != nil {
			return nil, dto.Failure("decode failed")
		}
		visit(e)
	}
	if res.Err() != nil {
		return nil, dto.Failure("query interrupted")
	}
	if err := tx.Commit().Error; err != nil {
		return nil, dto.Failure("read interrupted")
	}
	return &dto.Snapshot{Ceiling: ceiling, Latest: latest, Summary: summary}, nil
}
