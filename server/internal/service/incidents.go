package service

import (
	"context"
	"net/url"
	"sort"
	"strconv"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/model"
)

type example struct {
	Trace, Span, Message string
	At                   int64
}
type Incident struct {
	model.Signature
	ID           string
	Count, Users int
	First, Last  int64
	Trend        [12]int
	Examples     []example
	users        map[string]bool
}

func (g *Incident) Add(e wt.Event, lo, hi int64, limit int) {
	if g.users == nil {
		g.users = map[string]bool{}
	}
	g.Count++
	if g.First == 0 || e.At < g.First {
		g.First = e.At
	}
	g.Last = max(g.Last, e.At)
	g.Trend[(e.At-lo)*12/(hi-lo)]++
	if e.User != "" && e.User != "[敏感内容已隐藏]" {
		g.users[e.User] = true
		g.Users = len(g.users)
	}
	if model.UsableTrace(e.Trace) {
		if len(g.Examples) == 1 && g.Examples[0].Trace == "" {
			g.Examples = nil
		}
	} else if len(g.Examples) > 0 {
		return
	}
	if len(g.Examples) >= limit {
		return
	}
	for _, s := range g.Examples {
		if s.Trace == e.Trace {
			return
		}
	}
	message := e.Message
	if message == "" {
		message = e.Extra.Reason
	}
	sample := example{Message: model.Clip(message, 1024), At: e.At}
	if model.UsableTrace(e.Trace) {
		sample.Trace = e.Trace
		sample.Span = e.Span
	}
	g.Examples = append(g.Examples, sample)
}

func (a *Service) Incidents(ctx context.Context, q url.Values) (any, error) {
	p, svc := q.Get("project"), q.Get("service")
	lo, err1 := strconv.ParseInt(q.Get("from"), 10, 64)
	hi, err2 := strconv.ParseInt(q.Get("to"), 10, 64)
	if a.cfg.Projects[p] == nil || svc != "" && !a.cfg.Valid(p, svc) || err1 != nil || err2 != nil || lo < 0 || hi <= lo || hi-lo > 366*86400000 {
		return nil, model.Invalid("invalid scope")
	}
	rows, err := a.repo.Incidents(ctx, p, svc, lo, hi)
	if err != nil {
		return nil, model.Failure("incident query failed")
	}
	defer rows.Close()
	groups := map[model.Signature]*Incident{}
	count := 0
	limited := false
	for rows.Next() {
		if count == a.cfg.IncidentLimit {
			limited = true
			break
		}
		count++
		row, err := rows.Event()
		if err != nil {
			return nil, model.Failure("incident read failed")
		}
		e := row.Event
		if !model.Exceptional(e) {
			continue
		}
		e.Redact()
		key := model.Describe(e)
		if groups[key] == nil {
			groups[key] = &Incident{Signature: key, ID: key.ID(), users: map[string]bool{}}
		}
		groups[key].Add(e, lo, hi, a.cfg.SampleCount)
	}
	if rows.Err() != nil {
		return nil, model.Failure("incident read interrupted")
	}
	list := make([]*Incident, 0, len(groups))
	for _, g := range groups {
		list = append(list, g)
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		if a.Last != b.Last {
			return a.Last > b.Last
		}
		return a.ID < b.ID
	})
	page, _ := strconv.ParseInt(q.Get("page"), 10, 64)
	if page < 0 || page > 1000 {
		return nil, model.Invalid("invalid page")
	}
	offset := page * 100
	if offset < 0 || offset > int64(len(list)) {
		offset = int64(len(list))
	}
	return map[string]any{"rows": list[offset:min(offset+100, int64(len(list)))], "groups": len(list), "truncated": limited, "services": a.cfg.Projects[p], "days": a.cfg.SampleDays, "samples": a.cfg.SampleCount}, nil
}
