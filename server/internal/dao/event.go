package dao

import (
	"database/sql"
	"encoding/json"

	"gorm.io/gorm"

	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/entity"
	"watchtower.local/server/internal/model"
)

func eventRecord(e wt.Event) (entity.Event, error) {
	e.Redact()
	extra, err := json.Marshal(e.Extra)
	if err != nil {
		return entity.Event{}, err
	}
	return entity.Event{
		Project: e.Project, Service: e.Service, Kind: e.Kind, At: e.At,
		Name: e.Name, Level: e.Level, Message: e.Message, Trace: e.Trace,
		Span: e.Span, Parent: e.Parent, User: e.User, Agent: e.Agent,
		Function: e.Function, Resource: e.Resource, Task: e.Task, Code: e.Code,
		Value: e.Value, Failed: e.Failed, Extra: string(extra),
	}, nil
}

func scanEvent(db *gorm.DB, rows *sql.Rows) (model.Row, error) {
	var e entity.Event
	if err := db.ScanRows(rows, &e); err != nil {
		return model.Row{}, err
	}
	row := model.Row{ID: e.ID, Event: wt.Event{
		Project: e.Project, Service: e.Service, Kind: e.Kind, At: e.At,
		Name: e.Name, Level: e.Level, Message: e.Message, Value: e.Value, Failed: e.Failed,
		Fields: wt.Fields{
			Trace: e.Trace, Span: e.Span, Parent: e.Parent, User: e.User, Agent: e.Agent,
			Function: e.Function, Resource: e.Resource, Task: e.Task, Code: e.Code,
		},
	}}
	if e.Extra != "" {
		if err := json.Unmarshal([]byte(e.Extra), &row.Extra); err != nil {
			return model.Row{}, err
		}
	}
	return row, nil
}
