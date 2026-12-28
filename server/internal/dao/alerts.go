package dao

import (
	"database/sql"

	"gorm.io/gorm"

	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/entity"
)

func (st *Store) AlarmList(project string) ([]dto.Alarm, error) {
	q := st.db.Model(&entity.AlarmRule{})
	if project != "" {
		q = q.Where("project = ?", project)
	}
	var rows []entity.AlarmRule
	if err := q.Order("id DESC").Find(&rows).Error; err != nil {
		return nil, err
	}
	list := make([]dto.Alarm, 0, len(rows))
	for _, x := range rows {
		list = append(list, dto.Alarm{ID: x.ID, Project: x.Project, Service: x.Service, Signal: x.Indicator, Keyword: x.Keyword, Threshold: x.Threshold, Minutes: x.MinutesWindow, Active: x.Active, Muted: x.Muted, Changed: x.Changed, Created: x.Created, Last: x.ObservedValue})
	}
	return list, nil
}

func (st *Store) AlarmValue(x dto.Alarm, now int64) (sql.NullFloat64, error) {
	query := st.db.Model(&entity.Event{}).
		Where("project=? AND service=?", x.Project, x.Service).
		Where("at>=? AND at<?", now-int64(x.Minutes)*60000, now)
	var v sql.NullFloat64
	switch x.Signal {
	case "errorRate", "p99":
		ignored := st.db.Model(&entity.Rule{}).Select("1").
			Where("rules.project=events.project AND rules.service=events.service").
			Where("rules.name=events.name AND rules.code=events.code")
		query = query.Where("kind='in'").Where(statusSQL+" NOT IN ('SKIPPED','CANCELLED')").
			Where("NOT (failed=1 AND EXISTS (?))", ignored)
		if x.Signal == "p99" {
			ranked := query.Select("value,CUME_DIST() OVER(ORDER BY value) AS quant")
			query = st.db.Table("(?) AS ranked", ranked).Select("MIN(value)").Where("quant>=0.99")
		} else {
			query = query.Select("100*AVG(failed)")
		}
	case "heartbeat", "noData":
		if x.Signal == "heartbeat" {
			query = query.Where("kind='heartbeat'")
		} else {
			query = query.Where("kind<>'heartbeat'")
		}
		if x.Keyword != "" {
			query = query.Where("name=?", x.Keyword)
		}
		query = st.db.Table("(?) AS fresh", query.Select("1").Limit(1)).Select("COUNT(*)=0")
	case "business", "degraded":
		query = query.Select("COUNT(*)").Where("kind IN ('in','out','agent','function')")
		if x.Signal == "business" {
			query = query.Where(businessSQL + "='ERROR'")
		} else {
			query = query.Where(statusSQL + "='DEGRADED'")
		}
	case "keyword":
		query = query.Select("COUNT(*)").Where("kind='log' AND instr(message,?)>0", x.Keyword)
	case "cpu", "memory":
		name := "CPU (%)"
		if x.Signal == "memory" {
			name = "RSS (MiB)"
		}
		query = query.Select("MIN(value)").Where("kind='resource' AND name=?", name)
	case "dropped":
		samples := query.Select("MAX(value)-MIN(value) AS delta").Where("kind='resource' AND name='SDK dropped'").Group("resource")
		query = st.db.Table("(?) AS samples", samples).Select("SUM(delta)")
	case "agent":
		query = query.Select("COUNT(*)").Where("kind='agent' AND failed=1")
	case "zero":
		query = query.Select("COUNT(*)").Where("kind='rag'").
			Where("COALESCE(JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Payload.Decision.Source')),'') <> 'bypass'").
			Where("(COALESCE(JSON_LENGTH(extra,'$.Payload.Candidates'),0)=0 OR JSON_TYPE(JSON_EXTRACT(extra,'$.Payload.Candidates'))='NULL')")
	default:
		return v, dto.Invalid("invalid signal")
	}
	err := query.Row().Scan(&v)
	return v, err
}

func (st *Store) SaveState(x dto.Alarm, now int64, v sql.NullFloat64, active bool) error {

	return st.db.Transaction(func(tx *gorm.DB) error {
		if active != x.Active {
			state := "恢复"
			if active {
				state = "触发"
			}
			x.Changed = now
			h := entity.AlarmHistory{Project: x.Project, RuleID: x.ID, Service: x.Service, Indicator: x.Signal, Keyword: x.Keyword, State: state, Value: v.Float64, At: now}
			if err := tx.Create(&h).Error; err != nil {
				return err
			}
		}
		// Include false and NULL when an alarm recovers or has no observations.
		return tx.Model(&entity.AlarmRule{}).Where("id = ? AND project = ?", x.ID, x.Project).Updates(map[string]any{
			"active": active, "changed": x.Changed, "observed_value": v,
		}).Error
	})
}
func (st *Store) CreateAlarm(p string, x dto.Alarm, since int64) error {
	return st.db.Create(&entity.AlarmRule{Project: p, Service: x.Service, Indicator: x.Signal, Keyword: x.Keyword, Threshold: x.Threshold, MinutesWindow: x.Minutes, Created: since}).Error
}
func (st *Store) Mute(p string, id, until int64) error {
	return st.db.Model(&entity.AlarmRule{}).Where("id = ? AND project = ?", id, p).Update("muted", until).Error
}
func (st *Store) DeleteAlarm(p string, id int64) error {
	return st.db.Where("id = ? AND project = ?", id, p).Delete(&entity.AlarmRule{}).Error
}
func (st *Store) Alerts(p string) (any, error) {
	list, err := st.AlarmList(p)
	if err != nil {
		return nil, dto.Failure("read failed")
	}
	var rows []entity.AlarmHistory
	if err := st.db.Where("project = ?", p).Order("id DESC").Limit(100).Find(&rows).Error; err != nil {
		return nil, dto.Failure("history failed")
	}
	history := make([]dto.Transition, 0, len(rows))
	for _, h := range rows {
		history = append(history, dto.Transition{ID: h.ID, Rule: h.RuleID, At: h.At, Service: h.Service, Signal: h.Indicator, Keyword: h.Keyword, State: h.State, Value: h.Value})
	}
	return map[string]any{"rules": list, "history": history}, nil
}
