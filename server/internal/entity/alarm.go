package entity

import "database/sql"

type AlarmRule struct {
	ID            int64
	Project       string `gorm:"size:48"`
	Service       string `gorm:"size:48"`
	Indicator     string `gorm:"size:32"`
	Keyword       string `gorm:"size:128"`
	Threshold     float64
	MinutesWindow int   `gorm:"size:32"`
	Active        bool  `gorm:"default:false"`
	Muted         int64 `gorm:"default:0"`
	Changed       int64 `gorm:"default:0"`
	ObservedValue sql.NullFloat64
	Created       int64 `gorm:"default:0"`
}

func (AlarmRule) TableName() string { return "alarm_rules" }

type AlarmHistory struct {
	ID        int64  `gorm:"index:history,priority:2"`
	Project   string `gorm:"size:48;index:history,priority:1"`
	RuleID    int64
	Service   string `gorm:"size:48"`
	Indicator string `gorm:"size:32"`
	Keyword   string `gorm:"size:128"`
	State     string `gorm:"size:12"`
	Value     float64
	At        int64
}

func (AlarmHistory) TableName() string { return "alarm_history" }
