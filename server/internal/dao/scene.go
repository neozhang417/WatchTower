package dao

import (
	"context"
	"database/sql"

	"gorm.io/gorm"

	"watchtower.local/server/internal/dto"
)

func (st *Store) Scene(ctx context.Context, p, id string) (Cursor, error) {
	query := st.events(ctx).Where("project=? AND trace=? AND CAST(trace AS BINARY)=CAST(? AS BINARY)", p, id, id)
	if p == "ZTimer" {
		query = query.Where("service='ztimer'")
	}
	return st.stream(query.Order("at,id"))
}

func (st *Store) Incidents(ctx context.Context, p, svc string, lo, hi int64) (Cursor, error) {
	query := st.events(ctx).Where("project=? AND at>=? AND at<? AND (failed OR level='ERROR' OR "+businessSQL+"='ERROR' OR JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Status'))='DEGRADED')", p, lo, hi)
	if svc != "" {
		query = query.Where("service=?", svc)
	}
	if p == "ZTimer" {
		query = query.Where("service='ztimer'")
	}
	// Most recent representatives first. Skip old SDK completion records only
	// when the corresponding measurement really exists (logs-only is valid).
	query = query.Where(`COALESCE(JSON_EXTRACT(extra,'$.Completion'),false)<>true AND NOT (
 kind='log' AND span<>'' AND name<>'' AND JSON_EXTRACT(extra,'$.Started') IS NOT NULL AND
 EXISTS(SELECT 1 FROM events c WHERE c.project=events.project AND c.service=events.service AND c.trace=events.trace AND c.span=events.span AND c.name=events.name AND c.kind IN ('agent','function','in','out') AND events.message LIKE CONCAT(c.kind,' % ms')))`)
	return st.stream(query.Order("at DESC,trace,id DESC").Limit(st.cfg.IncidentLimit + 1))
}

// Cursor keeps exports streaming without exposing driver rows to services.
type Cursor interface {
	Next() bool
	Event() (dto.Row, error)
	Err() error
	Close() error
}

type cursor struct {
	*sql.Rows
	db *gorm.DB
}

func (c cursor) Event() (dto.Row, error) { return scanEvent(c.db, c.Rows) }
func (st *Store) stream(query *gorm.DB) (Cursor, error) {
	rows, err := query.Rows()
	if err != nil {
		return nil, err
	}
	return cursor{Rows: rows, db: st.db}, nil
}
