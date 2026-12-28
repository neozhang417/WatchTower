package dao

import (
	"context"
	"database/sql"

	"gorm.io/gorm"

	"watchtower.local/server/internal/model"
	"watchtower.local/server/internal/repository"
)

func (st *Store) Scene(ctx context.Context, p, id string) (repository.Cursor, error) {
	where := "project=? AND trace=? AND CAST(trace AS BINARY)=CAST(? AS BINARY)"
	if p == "ZTimer" {
		where += " AND service='ztimer'"
	}
	return st.stream(ctx, "SELECT * FROM events WHERE "+where+" ORDER BY at,id", p, id, id)
}

func (st *Store) Incidents(ctx context.Context, p, svc string, lo, hi int64) (repository.Cursor, error) {
	where := "project=? AND at>=? AND at<? AND (failed OR level='ERROR' OR " + businessSQL + "='ERROR' OR JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Status'))='DEGRADED')"
	args := []any{p, lo, hi}
	if svc != "" {
		where += " AND service=?"
		args = append(args, svc)
	}
	if p == "ZTimer" {
		where += " AND service='ztimer'"
	}
	// Most recent representatives first. Skip old SDK completion records only
	// when the corresponding measurement really exists (logs-only is valid).
	where += ` AND COALESCE(JSON_EXTRACT(extra,'$.Completion'),false)<>true AND NOT (
 kind='log' AND span<>'' AND name<>'' AND JSON_EXTRACT(extra,'$.Started') IS NOT NULL AND
 EXISTS(SELECT 1 FROM events c WHERE c.project=events.project AND c.service=events.service AND c.trace=events.trace AND c.span=events.span AND c.name=events.name AND c.kind IN ('agent','function','in','out') AND events.message LIKE CONCAT(c.kind,' % ms')))`
	return st.stream(ctx, "SELECT * FROM events WHERE "+where+" ORDER BY at DESC,trace,id DESC LIMIT ?", append(args, st.cfg.IncidentLimit+1)...)
}

type cursor struct {
	*sql.Rows
	db *gorm.DB
}

func (c cursor) Event() (model.Row, error) { return scanEvent(c.db, c.Rows) }
func (st *Store) stream(ctx context.Context, query string, args ...any) (repository.Cursor, error) {
	rows, err := st.db.WithContext(ctx).Raw(query, args...).Rows()
	if err != nil {
		return nil, err
	}
	return cursor{Rows: rows, db: st.db}, nil
}
