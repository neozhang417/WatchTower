package dto

import (
	"database/sql"

	wt "watchtower.local/sdk/log"
)

type Row struct {
	wt.Event
	ID      int64
	Ignored bool
}
type Alarm struct {
	ID                                int64
	Project, Service, Signal, Keyword string
	Threshold                         float64
	Minutes                           int
	Active                            bool
	Muted, Changed, Created           int64
	Last                              sql.NullFloat64
}
type Transition struct {
	ID, Rule, At                    int64
	Service, Signal, Keyword, State string
	Value                           float64
}
