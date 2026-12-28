package service

import (
	"context"
	"net/url"
	"sort"
	"strconv"

	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/entity"
)

type queryStore interface {
	Rules(string) []entity.Rule
	Search(context.Context, dto.Search, func(dto.Row)) (*dto.Snapshot, error)
}

func (a *Service) Query(ctx context.Context, q url.Values) (any, error) {
	return query(ctx, a.cfg, a.store, q)
}

func query(ctx context.Context, cfg config.Config, store queryStore, q url.Values) (any, error) {
	p, k := q.Get("project"), q.Get("kind")
	lo, errLo := strconv.ParseInt(q.Get("from"), 10, 64)
	hi, errHi := strconv.ParseInt(q.Get("to"), 10, 64)
	if errLo != nil || errHi != nil || hi > 253402300799999 || cfg.Projects[p] == nil || !allowedKind(k) || lo < 0 || hi <= lo || hi-lo > int64(366*86400000) {
		return nil, dto.Invalid("invalid query")
	}
	rr := []entity.Rule{}
	if k != "log" && k != "metric" && k != "resource" {
		rr = store.Rules(p)
	}
	ignored := map[entity.Rule]bool{}
	for _, x := range rr {
		ignored[x] = true
	}
	page, _ := strconv.ParseInt(q.Get("page"), 10, 64)
	if page < 0 || page > 1000000 {
		page = 0
	}
	var total Stats
	var rows []dto.Row
	bins := map[int64]*Stats{}
	groups := map[string]*Stats{}
	step := int64(60000)
	for _, n := range []int64{10000, 60000, 300000, 900000, 3600000, 86400000, 604800000} {
		step = n
		if (hi-lo)/step <= 90 {
			break
		}
	}
	if hi-lo >= 360000 && hi-lo <= 3600000 {
		step = 60000
	}
	offset := page * int64(cfg.PageSize)

	in := dto.Search{Project: p, Kind: k, Params: q, From: lo, To: hi, Step: step, Offset: offset}
	group, onlyFailed := q.Get("group"), q.Get("failed") == "1"
	snap, err := store.Search(ctx, in, func(e dto.Row) {
		e.Ignored = e.Failed && ignored[entity.Rule{Project: p, Service: e.Service, Name: e.Name, Code: e.Code}]
		if k == "log" {
			rows = append(rows, e)
			return
		}
		if onlyFailed && e.Ignored {
			return
		}
		if int64(total.Count) >= offset && len(rows) < cfg.PageSize {
			rows = append(rows, e)
		}
		total.Add(e)
		label := groupField(e, group)
		if groups[label] == nil {
			groups[label] = &Stats{Label: label}
		}
		groups[label].Add(e)
		t := (e.At-lo)/step*step + lo
		if bins[t] == nil {
			bins[t] = &Stats{Label: strconv.FormatInt(t, 10)}
		}
		bins[t].Add(e)

	})
	if err != nil {
		return nil, err
	}
	ceiling, latest, summary := snap.Ceiling, snap.Latest, snap.Summary
	if k == "log" {
		total.Count = summary.Count
		return map[string]any{"pageSize": cfg.PageSize, "groupLimit": cfg.GroupLimit, "total": total, "rows": rows, "ceiling": strconv.FormatInt(ceiling, 10), "summary": summary, "groups": []Stats{}, "series": []Stats{}, "rules": rr, "latest": latest, "services": cfg.Projects[p], "step": step}, nil
	}
	total.Finish()
	var list []*Stats
	for _, v := range groups {
		v.Finish()
		list = append(list, v)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Count == list[j].Count {
			return list[i].Label < list[j].Label
		}
		return list[i].Count > list[j].Count
	})
	if len(list) > cfg.GroupLimit {
		list = list[:cfg.GroupLimit]
	}
	var series []*Stats
	for t := lo; t < hi; t += step {
		b := bins[t]
		if b == nil {
			b = &Stats{Label: strconv.FormatInt(t, 10)}
		}
		b.Finish()
		series = append(series, b)
	}
	return map[string]any{"pageSize": cfg.PageSize, "groupLimit": cfg.GroupLimit, "total": total, "rows": rows, "ceiling": strconv.FormatInt(ceiling, 10), "groups": list, "series": series, "rules": rr, "latest": latest, "services": cfg.Projects[p], "step": step}, nil
}
