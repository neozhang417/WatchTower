// Package repository defines storage contracts for WatchTower services.
package repository

import (
	"context"
	"database/sql"
	"net/url"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/model"
)

// Cursor keeps exports streaming without exposing driver rows to services.
type Cursor interface {
	Next() bool
	Event() (model.Row, error)
	Err() error
	Close() error
}

type Events interface {
	Append([]wt.Event, string) (bool, error)
	Search(context.Context, dto.Search, func(model.Row)) (*dto.Snapshot, error)
	Scene(context.Context, string, string) (Cursor, error)
	Incidents(context.Context, string, string, int64, int64) (Cursor, error)
	Traces(context.Context, url.Values) (any, error)
	Surrounding(context.Context, url.Values) (any, error)
	Analysis(context.Context, url.Values) (any, error)
	Rules(string) []model.Rule
	ChangeRules(context.Context, dto.RuleChange, bool) error
}
type Alarms interface {
	AlarmList(string) ([]model.Alarm, error)
	AlarmValue(model.Alarm, int64) (sql.NullFloat64, error)
	SaveState(model.Alarm, int64, sql.NullFloat64, bool) error
	Alerts(string) (any, error)
	CreateAlarm(string, model.Alarm, int64) error
	Mute(string, int64, int64) error
	DeleteAlarm(string, int64) error
}
type Store interface {
	Events
	Alarms
	Runtime() map[string]float64
	Cleanup(int64) error
}
