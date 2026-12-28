package mysql

import (
	"database/sql"
	"gorm.io/gorm"
	"watchtower.local/server/internal/model"
)

type alarmRule struct {
	ID                                   int64
	Project, Service, Indicator, Keyword string
	Threshold                            float64
	MinutesWindow                        int
	Active                               bool
	Muted, Changed, Created              int64
	ObservedValue                        sql.NullFloat64
}

func (alarmRule) TableName() string { return "alarm_rules" }

type alarmHistory struct {
	ID, RuleID, At                              int64
	Project, Service, Indicator, Keyword, State string
	Value                                       float64
}

func (alarmHistory) TableName() string { return "alarm_history" }

func (st *Store) AlarmList(project string) ([]model.Alarm, error) {
	q := st.db.Model(&alarmRule{})
	if project != "" {
		q = q.Where("project = ?", project)
	}
	var rows []alarmRule
	if err := q.Order("id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	list := make([]model.Alarm, 0, len(rows))
	for _, x := range rows {
		list = append(list, model.Alarm{ID: x.ID, Project: x.Project, Service: x.Service, Signal: x.Indicator, Keyword: x.Keyword, Threshold: x.Threshold, Minutes: x.MinutesWindow, Active: x.Active, Muted: x.Muted, Changed: x.Changed, Created: x.Created, Last: x.ObservedValue})
	}
	return list, nil
}

func (st *Store) AlarmValue(x model.Alarm, now int64) (sql.NullFloat64, error) {
	scope := " FROM events WHERE project=? AND service=? AND at>=? AND at<?"
	args := []any{x.Project, x.Service, now - int64(x.Minutes)*60000, now}
	var v sql.NullFloat64
	var selectSQL string
	switch x.Signal {
	case "errorRate", "p99":
		scope += " AND kind='in' AND " + statusSQL + " NOT IN ('SKIPPED','CANCELLED') AND NOT (failed=1 AND EXISTS (SELECT 1 FROM rules r WHERE r.project=events.project AND r.service=events.service AND r.name=events.name AND r.code=events.code))"
		selectSQL = "SELECT 100*AVG(failed)" + scope
		if x.Signal == "p99" {
			selectSQL = "SELECT MIN(value) FROM (SELECT value,CUME_DIST() OVER(ORDER BY value) AS quant" + scope + ") ranked WHERE quant>=0.99"
		}
	case "heartbeat", "noData":
		if x.Signal == "heartbeat" {
			scope += " AND kind='heartbeat'"
		} else {
			scope += " AND kind<>'heartbeat'"
		}
		if x.Keyword != "" {
			scope += " AND name=?"
			args = append(args, x.Keyword)
		}
		// Use presence, not count: one fresh sample is enough to recover.
		selectSQL = "SELECT NOT EXISTS(SELECT 1" + scope + ")"
	case "business", "degraded":
		scope += " AND kind IN ('in','out','agent','function')"
		if x.Signal == "business" {
			scope += " AND " + businessSQL + "='ERROR'"
		} else {
			scope += " AND " + statusSQL + "='DEGRADED'"
		}
		selectSQL = "SELECT COUNT(*)" + scope
	case "keyword":
		selectSQL = "SELECT COUNT(*)" + scope + " AND kind='log' AND instr(message,?)>0"
		args = append(args, x.Keyword)
	case "cpu", "memory":
		selectSQL = "SELECT MIN(value)" + scope + " AND kind='resource' AND name=?"
		name := "CPU (%)"
		if x.Signal == "memory" {
			name = "RSS (MiB)"
		}
		args = append(args, name)
	case "dropped":
		selectSQL = "SELECT SUM(delta) FROM (SELECT MAX(value)-MIN(value) AS delta" + scope + " AND kind='resource' AND name='SDK dropped' GROUP BY resource) samples"
	case "agent":
		selectSQL = "SELECT COUNT(*)" + scope + " AND kind='agent' AND failed=1"
	case "zero":
		selectSQL = "SELECT COUNT(*)" + scope + " AND kind='rag' AND COALESCE(JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Payload.Decision.Source')),'') <> 'bypass' AND (COALESCE(JSON_LENGTH(extra,'$.Payload.Candidates'),0)=0 OR JSON_TYPE(JSON_EXTRACT(extra,'$.Payload.Candidates'))='NULL')"
	}
	err := st.db.Raw(selectSQL, args...).Row().Scan(&v)
	return v, err
}

func (st *Store) SaveState(x model.Alarm, now int64, v sql.NullFloat64, active bool) error {

	return st.db.Transaction(func(tx *gorm.DB) error {
		if active != x.Active {
			state := "恢复"
			if active {
				state = "触发"
			}
			x.Changed = now
			h := alarmHistory{Project: x.Project, RuleID: x.ID, Service: x.Service, Indicator: x.Signal, Keyword: x.Keyword, State: state, Value: v.Float64, At: now}
			if err := tx.Create(&h).Error; err != nil {
				return err
			}
		}
		// Include false and NULL when an alarm recovers or has no observations.
		return tx.Model(&alarmRule{}).Where("id = ? AND project = ?", x.ID, x.Project).Updates(map[string]any{
			"active": active, "changed": x.Changed, "observed_value": v,
		}).Error
	})
}
func (st *Store) CreateAlarm(p string, x model.Alarm, since int64) error {
	return st.db.Create(&alarmRule{Project: p, Service: x.Service, Indicator: x.Signal, Keyword: x.Keyword, Threshold: x.Threshold, MinutesWindow: x.Minutes, Created: since}).Error
}
func (st *Store) Mute(p string, id, until int64) error {
	return st.db.Model(&alarmRule{}).Where("id = ? AND project = ?", id, p).Update("muted", until).Error
}
func (st *Store) DeleteAlarm(p string, id int64) error {
	return st.db.Where("id = ? AND project = ?", id, p).Delete(&alarmRule{}).Error
}
func (st *Store) Alerts(p string) (any, error) {
	list, err := st.AlarmList(p)
	if err != nil {
		return nil, model.Failure("read failed")
	}
	var rows []alarmHistory
	if err := st.db.Where("project = ?", p).Order("id DESC").Limit(100).Find(&rows).Error; err != nil {
		return nil, model.Failure("history failed")
	}
	history := make([]model.Transition, 0, len(rows))
	for _, h := range rows {
		history = append(history, model.Transition{ID: h.ID, Rule: h.RuleID, At: h.At, Service: h.Service, Signal: h.Indicator, Keyword: h.Keyword, State: h.State, Value: h.Value})
	}
	return map[string]any{"rules": list, "history": history}, nil
}
