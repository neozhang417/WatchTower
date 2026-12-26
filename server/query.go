package main

import (
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
	wt "watchtower.local/sdk/log"
)

type Row struct {
	wt.Event
	ID      int64
	Ignored bool
}
type Stats struct {
	Label                           string
	Count, Failed, Ignored, Success int
	P95, P99, Avg, Max              float64
	values                          []float64
}

func (s *Stats) add(e Row) {
	s.Count++
	if e.Ignored {
		s.Ignored++
		return
	}
	if e.Failed {
		s.Failed++
	} else {
		s.Success++
	}
	s.values = append(s.values, e.Value)
	s.Avg += e.Value
}
func (s *Stats) finish() {
	n := len(s.values)
	if n == 0 {
		return
	}
	sort.Float64s(s.values)
	s.P95 = s.values[int(math.Ceil(.95*float64(n)))-1]
	s.P99 = s.values[int(math.Ceil(.99*float64(n)))-1]
	s.Max = s.values[n-1]
	s.Avg /= float64(n)
	s.values = nil
}
func field(e Row, k string) string {
	switch k {
	case "name":
		return e.Name
	case "service":
		return e.Service
	case "agent":
		return e.Agent
	case "func":
		return e.Function
	case "user":
		return e.User
	case "resource":
		return e.Resource
	case "task":
		return e.Task
	case "code":
		return e.Code
	case "level":
		return e.Level
	case "trace":
		return e.Trace
	case "span":
		return e.Span
	case "parent":
		return e.Parent
	}
	return ""
}
func num(s string) int64 { v, _ := strconv.ParseInt(s, 10, 64); return v }
func query(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, k := q.Get("project"), q.Get("kind")
	lo, hi := num(q.Get("from")), num(q.Get("to"))
	if projects[p] == nil || !allowed[k] || lo < 0 || hi <= lo || hi-lo > int64(366*86400000) {
		http.Error(w, "invalid query", 400)
		return
	}
	rr := rules(p)
	ignored := map[Rule]bool{}
	for _, x := range rr {
		ignored[x] = true
	}
	scope := "project=? AND kind=?"
	if p == "ZTimer" {
		if k == "resource" {
			scope += " AND service IN ('xtimer','WSL')"
		} else {
			scope += " AND service='xtimer'"
		}
	}
	where := scope + " AND at>=? AND at<?"
	args := []any{p, k, lo, hi}
	for _, col := range []string{"service", "name", "level", "agent", "func", "user", "task", "resource", "code", "trace", "span", "parent"} {
		if v := q.Get(col); v != "" {
			where += " AND " + col + "=?"
			args = append(args, v)
		}
	}
	if v := q.Get("q"); v != "" {
		where += " AND instr(lower(message),lower(?))>0"
		args = append(args, v)
	}
	for _, v := range strings.Split(q.Get("exclude"), ",") {
		if v != "" {
			where += " AND code<>?"
			args = append(args, strings.TrimSpace(v))
		}
	}
	if q.Get("failed") == "1" {
		where += " AND failed=1"
	}
	var latest int64
	db.QueryRowContext(r.Context(), "SELECT coalesce(max(at),0) FROM events WHERE "+scope, p, k).Scan(&latest)
	page := num(q.Get("page"))
	if page < 0 || page > 1000000 {
		page = 0
	}
	var total Stats
	var rows []Row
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
	offset := page * 80
	sql := "SELECT * FROM events WHERE " + where + " ORDER BY at DESC,id DESC"
	if k == "log" {
		if err := db.QueryRowContext(r.Context(), "SELECT count(*) FROM events WHERE "+where, args...).Scan(&total.Count); err != nil {
			http.Error(w, "query failed", 500)
			return
		}
		sql += " LIMIT 80 OFFSET ?"
		args = append(args, offset)
	}
	res, err := db.QueryContext(r.Context(), sql, args...)
	if err != nil {
		http.Error(w, "query failed", 500)
		return
	}
	defer res.Close()
	for res.Next() {
		var e Row
		if err := res.Scan(&e.ID, &e.Project, &e.Service, &e.Kind, &e.At, &e.Name, &e.Level, &e.Message, &e.Trace, &e.Span, &e.Parent, &e.User, &e.Agent, &e.Function, &e.Resource, &e.Task, &e.Code, &e.Value, &e.Failed); err != nil {
			http.Error(w, "decode failed", 500)
			return
		}
		e.Ignored = e.Failed && ignored[Rule{p, e.Service, e.Name, e.Code}]
		if k == "log" {
			rows = append(rows, e)
			continue
		}
		if q.Get("failed") == "1" && e.Ignored {
			continue
		}
		if int64(total.Count) >= offset && len(rows) < 80 {
			rows = append(rows, e)
		}
		total.add(e)
		label := field(e, q.Get("group"))
		if groups[label] == nil {
			groups[label] = &Stats{Label: label}
		}
		groups[label].add(e)
		t := (e.At-lo)/step*step + lo
		if bins[t] == nil {
			bins[t] = &Stats{Label: strconv.FormatInt(t, 10)}
		}
		bins[t].add(e)
	}
	if res.Err() != nil {
		http.Error(w, "query interrupted", 500)
		return
	}
	total.finish()
	var list []*Stats
	for _, v := range groups {
		v.finish()
		list = append(list, v)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Count == list[j].Count {
			return list[i].Label < list[j].Label
		}
		return list[i].Count > list[j].Count
	})
	if len(list) > 200 {
		list = list[:200]
	}
	var series []*Stats
	for t := lo; t < hi; t += step {
		b := bins[t]
		if b == nil {
			b = &Stats{Label: strconv.FormatInt(t, 10)}
		}
		b.finish()
		series = append(series, b)
	}
	reply(w, map[string]any{"total": total, "rows": rows, "groups": list, "series": series, "rules": rr, "latest": latest, "services": projects[p], "step": step})
}
