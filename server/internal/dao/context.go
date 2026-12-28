package dao

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strconv"

	"gorm.io/gorm"

	"watchtower.local/server/internal/dto"
)

func (st *Store) Surrounding(ctx context.Context, q url.Values) (any, error) {
	p := q.Get("project")
	id, err := strconv.ParseInt(q.Get("id"), 10, 64)
	if err != nil || st.cfg.Projects[p] == nil {
		return nil, dto.Invalid("bad request")
	}
	var at int64
	var svc string
	err = st.events(ctx).Select("at,service").Where("project=? AND id=? AND kind='log'", p, id).Row().Scan(&at, &svc)
	if errors.Is(err, sql.ErrNoRows) || !st.cfg.Valid(p, svc) {
		return nil, dto.Missing("missing")
	}
	if err != nil {
		return nil, dto.Failure("query failed")
	}
	base := st.events(ctx).Where("project=? AND service=? AND kind='log'", p, svc).Session(&gorm.Session{})
	before := base.Where("(at,id)<(?,?)", at, id).Order("at DESC,id DESC").Limit(50)
	after := base.Where("(at,id)>=(?,?)", at, id).Order("at,id").Limit(51)
	rows, err := st.db.WithContext(ctx).Table("((?) UNION ALL (?)) AS nearby", before, after).Order("at,id").Rows()
	if err != nil {
		return nil, dto.Failure("query failed")
	}
	defer rows.Close()
	out := []dto.Row{}
	for rows.Next() {
		e, err := scanEvent(st.db, rows)
		if err != nil {
			return nil, dto.Failure("decode failed")
		}
		out = append(out, e)
	}
	if rows.Err() != nil {
		return nil, dto.Failure("read failed")
	}
	return out, nil
}
