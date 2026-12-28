package entity

import "database/sql"

type AlarmRule struct {
	ID                                   int64
	Project, Service, Indicator, Keyword string
	Threshold                            float64
	MinutesWindow                        int
	Active                               bool
	Muted, Changed, Created              int64
	ObservedValue                        sql.NullFloat64
}

func (AlarmRule) TableName() string { return "alarm_rules" }

type AlarmHistory struct {
	ID, RuleID, At                              int64
	Project, Service, Indicator, Keyword, State string
	Value                                       float64
}

func (AlarmHistory) TableName() string { return "alarm_history" }
