package service

import (
	"math"
	"strings"
	"time"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/model"
)

var signals = map[string]bool{"heartbeat": true, "noData": true, "business": true, "degraded": true, "errorRate": true, "p99": true, "cpu": true, "memory": true, "keyword": true, "dropped": true, "agent": true, "zero": true}

func (a *Service) Evaluate(now int64) error {
	a.alarmLock.Lock()
	defer a.alarmLock.Unlock()
	list, err := a.repo.AlarmList("")
	if err != nil {
		return err
	}
	for _, x := range list {
		v, err := a.repo.AlarmValue(x, now)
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

		if err := a.repo.SaveState(x, now, v, active); err != nil {
			return err
		}
	}
	return nil
}
func (a *Service) Alerts(p string, action AlarmAction, x model.Alarm) (any, error) {
	if a.cfg.Projects[p] == nil {
		return nil, model.Invalid("project")
	}
	if action == ListAlarms {
		return a.repo.Alerts(p)
	}
	x.Service = config.Canonical(p, x.Service)
	var err error
	a.alarmLock.Lock()
	defer a.alarmLock.Unlock()
	switch action {
	case CreateAlarm:
		var since int64
		if x.Signal == "heartbeat" || x.Signal == "noData" {
			x.Threshold = 0
			x.Keyword = strings.TrimSpace(x.Keyword)
			if x.Signal == "heartbeat" && x.Keyword == "" {
				x.Keyword = "sdk"
			}
			since = time.Now().UnixMilli()
		}
		if (!a.cfg.Valid(p, x.Service) && !(x.Service == "WSL" && (x.Signal == "cpu" || x.Signal == "memory"))) || !signals[x.Signal] || x.Minutes < 1 || x.Minutes > 60 || x.Threshold < 0 || math.IsNaN(x.Threshold) || len(x.Keyword) > 128 || wt.Redact(x.Keyword) != x.Keyword || x.Signal == "keyword" && x.Keyword == "" {
			return nil, model.Invalid("bad rule")
		}

		err = a.repo.CreateAlarm(p, x, since)
	case MuteAlarm:
		var until int64
		if x.Muted > 0 {
			until = time.Now().Add(a.cfg.MuteDuration).UnixMilli()
		}
		err = a.repo.Mute(p, x.ID, until)
	case DeleteAlarm:
		err = a.repo.DeleteAlarm(p, x.ID)
	default:
		return nil, model.Invalid("bad action")
	}
	if err != nil {
		return nil, model.Failure("save failed")
	}
	return nil, nil
}

type AlarmAction int

const (
	ListAlarms AlarmAction = iota
	CreateAlarm
	MuteAlarm
	DeleteAlarm
)
