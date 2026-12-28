package mysql

import (
	"database/sql"
	"watchtower.local/server/internal/model"
)

const alarmCols = "id,project,service,indicator,keyword,threshold,minutes_window,active,muted,changed,observed_value,created"

func (st *Store) AlarmList(project string) ([]model.Alarm, error) {
	q := "SELECT " + alarmCols + " FROM alarm_rules"
	var args []any
	if project != "" {
		q += " WHERE project=?"
		args = append(args, project)
	}
	rows, err := st.db.Query(q+" ORDER BY id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	a := []model.Alarm{}
	for rows.Next() {
		var x model.Alarm
		if err = rows.Scan(&x.ID, &x.Project, &x.Service, &x.Signal, &x.Keyword, &x.Threshold, &x.Minutes, &x.Active, &x.Muted, &x.Changed, &x.Last, &x.Created); err != nil {
			return nil, err
		}
		a = append(a, x)
	}
	return a, rows.Err()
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
	err := st.db.QueryRow(selectSQL, args...).Scan(&v)
	return v, err
}

func (st *Store) SaveState(x model.Alarm, now int64, v sql.NullFloat64, active bool) error {
	tx, err := st.db.Begin()
	if err != nil {
		return err
	}
	if active != x.Active {
		state := "恢复"
		if active {
			state = "触发"
		}
		x.Changed = now
		_, err = tx.Exec("INSERT INTO alarm_history(project,rule_id,service,indicator,keyword,state,value,at) VALUES(?,?,?,?,?,?,?,?)", x.Project, x.ID, x.Service, x.Signal, x.Keyword, state, v, now)
	}
	if err == nil {
		_, err = tx.Exec("UPDATE alarm_rules SET active=?,changed=?,observed_value=? WHERE id=?", active, x.Changed, v, x.ID)
	}
	if err != nil {
		tx.Rollback()
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	return nil
}
func (st *Store) CreateAlarm(p string, x model.Alarm, since int64) error {
	_, err := st.db.Exec("INSERT INTO alarm_rules(project,service,indicator,keyword,threshold,minutes_window,created) VALUES(?,?,?,?,?,?,?)", p, x.Service, x.Signal, x.Keyword, x.Threshold, x.Minutes, since)
	return err
}
func (st *Store) Mute(p string, id, until int64) error {
	_, err := st.db.Exec("UPDATE alarm_rules SET muted=? WHERE id=? AND project=?", until, id, p)
	return err
}
func (st *Store) DeleteAlarm(p string, id int64) error {
	_, err := st.db.Exec("DELETE FROM alarm_rules WHERE id=? AND project=?", id, p)
	return err
}
func (st *Store) Alerts(p string) (any, error) {
	list, err := st.AlarmList(p)
	if err != nil {
		return nil, model.Failure("read failed")
	}
	rows, err := st.db.Query("SELECT id,rule_id,service,indicator,keyword,state,value,at FROM alarm_history WHERE project=? ORDER BY id DESC LIMIT 100", p)
	if err != nil {
		return nil, model.Failure("history failed")
	}
	defer rows.Close()
	history := []model.Transition{}
	for rows.Next() {
		var x model.Transition
		if rows.Scan(&x.ID, &x.Rule, &x.Service, &x.Signal, &x.Keyword, &x.State, &x.Value, &x.At) != nil {
			return nil, model.Failure("history failed")
		}
		history = append(history, x)
	}
	return map[string]any{"rules": list, "history": history}, nil
}
