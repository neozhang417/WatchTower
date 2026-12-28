package service

import (
	"math"
	"strings"
	"time"

	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/dto"
)

var signals = map[string]bool{"heartbeat": true, "noData": true, "business": true, "degraded": true, "errorRate": true, "p99": true, "cpu": true, "memory": true, "keyword": true, "dropped": true, "agent": true, "zero": true}

func (a *Service) Evaluate(now int64) error {
	a.alarmLock.Lock()
	defer a.alarmLock.Unlock()
	list, err := a.store.AlarmList("")
	if err != nil {
		return err
	}
	for _, x := range list {
		v, err := a.store.AlarmValue(x, now)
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

		if err := a.store.SaveState(x, now, v, active); err != nil {
			return err
		}
	}
	return nil
}
func (a *Service) Alerts(p string, action AlarmAction, x dto.Alarm) (any, error) {
	if a.cfg.Projects[p] == nil {
		return nil, dto.Invalid("project")
	}
	if action == ListAlarms {
		return a.store.Alerts(p)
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
			return nil, dto.Invalid("bad rule")
		}

		err = a.store.CreateAlarm(p, x, since)
	case MuteAlarm:
		var until int64
		if x.Muted > 0 {
			until = time.Now().Add(a.cfg.MuteDuration).UnixMilli()
		}
		err = a.store.Mute(p, x.ID, until)
	case DeleteAlarm:
		err = a.store.DeleteAlarm(p, x.ID)
	default:
		return nil, dto.Invalid("bad action")
	}
	if err != nil {
		return nil, dto.Failure("save failed")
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
