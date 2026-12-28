package dao

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"strconv"

	"watchtower.local/server/internal/model"
)

func (st *Store) Surrounding(ctx context.Context, q url.Values) (any, error) {
	p := q.Get("project")
	id, err := strconv.ParseInt(q.Get("id"), 10, 64)
	if err != nil || st.cfg.Projects[p] == nil {
		return nil, model.Invalid("bad request")
	}
	var at int64
	var svc string
	err = st.db.WithContext(ctx).Raw("SELECT at,service FROM events WHERE project=? AND id=? AND kind='log'", p, id).Row().Scan(&at, &svc)
	if errors.Is(err, sql.ErrNoRows) || !st.cfg.Valid(p, svc) {
		return nil, model.Missing("missing")
	}
	if err != nil {
		return nil, model.Failure("query failed")
	}
	const scope = "SELECT * FROM events WHERE project=? AND service=? AND kind='log' AND "
	rows, err := st.db.WithContext(ctx).Raw("("+scope+"(at,id)<(?,?) ORDER BY at DESC,id DESC LIMIT 50) UNION ALL ("+scope+"(at,id)>=(?,?) ORDER BY at,id LIMIT 51) ORDER BY at,id", p, svc, at, id, p, svc, at, id).Rows()
	if err != nil {
		return nil, model.Failure("query failed")
	}
	defer rows.Close()
	out := []model.Row{}
	for rows.Next() {
		e, err := scanEvent(st.db, rows)
		if err != nil {
			return nil, model.Failure("decode failed")
		}
		out = append(out, e)
	}
	if rows.Err() != nil {
		return nil, model.Failure("read failed")
	}
	return out, nil
}
