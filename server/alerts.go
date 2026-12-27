package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"
	wt "watchtower.local/sdk/log"
)

type alarm struct {
	ID                                int64
	Project, Service, Signal, Keyword string
	Threshold                         float64
	Minutes                           int
	Active                            bool
	Muted, Changed, Created           int64
	Last                              sql.NullFloat64
}
type transition struct {
	ID, Rule, At                    int64
	Service, Signal, Keyword, State string
	Value                           float64
}

const alarmCols = "id,project,service,indicator,keyword,threshold,minutes_window,active,muted,changed,observed_value,created"

var alarmLock sync.Mutex
var signals = map[string]bool{"heartbeat": true, "noData": true, "business": true, "degraded": true, "errorRate": true, "p99": true, "cpu": true, "memory": true, "keyword": true, "dropped": true, "agent": true, "zero": true}

func alarmList(project string) ([]alarm, error) {
	q := "SELECT " + alarmCols + " FROM alarm_rules"
	var args []any
	if project != "" {
		q += " WHERE project=?"
		args = append(args, project)
	}
	rows, err := db.Query(q+" ORDER BY id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	a := []alarm{}
	for rows.Next() {
		var x alarm
		if err = rows.Scan(&x.ID, &x.Project, &x.Service, &x.Signal, &x.Keyword, &x.Threshold, &x.Minutes, &x.Active, &x.Muted, &x.Changed, &x.Last, &x.Created); err != nil {
			return nil, err
		}
		a = append(a, x)
	}
	return a, rows.Err()
}
func alarmValue(x alarm, now int64) (sql.NullFloat64, error) {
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
	err := db.QueryRow(selectSQL, args...).Scan(&v)
	return v, err
}
func evaluate(now int64) error {
	alarmLock.Lock()
	defer alarmLock.Unlock()
	list, err := alarmList("")
	if err != nil {
		return err
	}
	for _, x := range list {
		v, err := alarmValue(x, now)
		if err != nil {
			return err
		}
		active := x.Active
		if (x.Signal == "heartbeat" || x.Signal == "noData") && !x.Active && now < x.Created+int64(x.Minutes)*60000 && v.Valid && v.Float64 == 1 {
			v.Valid = false
		}
		if v.Valid && now >= x.Muted {
			active = v.Float64 > x.Threshold
		}
		tx, err := db.Begin()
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
	}
	return nil
}
func watchAlerts() {
	for {
		if err := evaluate(time.Now().UnixMilli()); err != nil {
			log.Print(err)
		}
		time.Sleep(15 * time.Second)
	}
}
func alerts(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("project")
	if projects[p] == nil {
		http.Error(w, "project", 400)
		return
	}
	if r.Method != "GET" {
		var x alarm
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&x) != nil {
			http.Error(w, "invalid", 400)
			return
		}
		x.Service = canonical(p, x.Service)
		var err error
		alarmLock.Lock()
		defer alarmLock.Unlock()
		switch r.Method {
		case "POST":
			var since int64
			if x.Signal == "heartbeat" || x.Signal == "noData" {
				x.Threshold = 0
				x.Keyword = strings.TrimSpace(x.Keyword)
				if x.Signal == "heartbeat" && x.Keyword == "" {
					x.Keyword = "sdk"
				}
				since = time.Now().UnixMilli()
			}
			if (!valid(p, x.Service) && !(x.Service == "WSL" && (x.Signal == "cpu" || x.Signal == "memory"))) || !signals[x.Signal] || x.Minutes < 1 || x.Minutes > 60 || x.Threshold < 0 || math.IsNaN(x.Threshold) || len(x.Keyword) > 128 || wt.Redact(x.Keyword) != x.Keyword || x.Signal == "keyword" && x.Keyword == "" {
				http.Error(w, "bad rule", 400)
				return
			}
			_, err = db.Exec("INSERT INTO alarm_rules(project,service,indicator,keyword,threshold,minutes_window,created) VALUES(?,?,?,?,?,?,?)", p, x.Service, x.Signal, x.Keyword, x.Threshold, x.Minutes, since)
		case "PATCH":
			until := int64(0)
			if x.Muted > 0 {
				until = time.Now().Add(30 * time.Minute).UnixMilli()
			}
			_, err = db.Exec("UPDATE alarm_rules SET muted=? WHERE id=? AND project=?", until, x.ID, p)
		case "DELETE":
			_, err = db.Exec("DELETE FROM alarm_rules WHERE id=? AND project=?", x.ID, p)
		}
		if err != nil {
			http.Error(w, "save failed", 500)
			return
		}
		w.WriteHeader(204)
		return
	}
	list, err := alarmList(p)
	if err != nil {
		http.Error(w, "read failed", 500)
		return
	}
	rows, err := db.Query("SELECT id,rule_id,service,indicator,keyword,state,value,at FROM alarm_history WHERE project=? ORDER BY id DESC LIMIT 100", p)
	if err != nil {
		http.Error(w, "history failed", 500)
		return
	}
	defer rows.Close()
	history := []transition{}
	for rows.Next() {
		var x transition
		if rows.Scan(&x.ID, &x.Rule, &x.Service, &x.Signal, &x.Keyword, &x.State, &x.Value, &x.At) != nil {
			http.Error(w, "history failed", 500)
			return
		}
		history = append(history, x)
	}
	reply(w, map[string]any{"rules": list, "history": history})
}
