package main

import (
	"database/sql"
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
	Label                                               string
	Inactive, BusinessSuccess, BusinessFailed, Degraded int
	Timeouts, Retries                                   int
	Count, Failed, Ignored, Success                     int
	P95, P99, Avg, Max                                  float64
	values                                              []float64
}

func (s *Stats) add(e Row) {
	s.Count++
	if e.Extra.Business == wt.Success {
		s.BusinessSuccess++
	}
	if e.Extra.Business == wt.Failure {
		s.BusinessFailed++
	}
	if e.Extra.Status == wt.Degraded {
		s.Degraded++
	}
	if e.Ignored {
		s.Ignored++
		return
	}
	if e.Extra.Status == wt.Skipped || e.Extra.Status == wt.Cancelled {
		s.Inactive++
		return
	}
	if e.Extra.Timeout || e.Extra.Status == wt.Timeout || strings.EqualFold(e.Code, "TIMEOUT") {
		s.Timeouts++
	}
	if e.Extra.Status == wt.Retry && e.Extra.Retries == 0 {
		s.Retries++
	}
	s.Retries += e.Extra.Retries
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
	if strings.HasPrefix(k, "tag.") {
		return e.Extra.Tags[k[4:]]
	}
	switch k {
	case "business":
		return e.Extra.Business
	case "status":
		if e.Extra.Status == "" {
			if e.Failed {
				if e.Code == "TIMEOUT" || e.Extra.Timeout {
					return wt.Timeout
				}
				return wt.Failure
			}
			return wt.Success
		}
		return e.Extra.Status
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
	lo, errLo := strconv.ParseInt(q.Get("from"), 10, 64)
	hi, errHi := strconv.ParseInt(q.Get("to"), 10, 64)
	if errLo != nil || errHi != nil || hi > 253402300799999 || projects[p] == nil || !allowed[k] || lo < 0 || hi <= lo || hi-lo > int64(366*86400000) {
		http.Error(w, "invalid query", 400)
		return
	}
	rr := []Rule{}
	if k != "log" && k != "metric" && k != "resource" {
		rr = rules(p)
	}
	ignored := map[Rule]bool{}
	for _, x := range rr {
		ignored[x] = true
	}
	scope := "project=? AND kind=?"
	if p == "ZTimer" {
		scope += " AND service IN ('ztimer','WSL')"
	}
	where := scope
	args := []any{p, k}
	for _, col := range []string{"service", "name", "level", "agent", "func", "user", "task", "resource", "code", "trace", "span", "parent"} {
		if v := q.Get(col); v != "" {
			where += " AND " + col + "=?"
			args = append(args, v)
		}
	}
	if s := q.Get("status"); s != "" {
		where += " AND " + statusSQL + "=?"
		args = append(args, s)
	}
	if b := q.Get("business"); b != "" {
		where += " AND " + businessSQL + "=?"
		args = append(args, b)
	}
	if raw := q.Get("expr"); raw != "" {
		clause, params, err := expression(raw)
		if err != nil {
			http.Error(w, "invalid expression", 400)
			return
		}
		where += " AND (" + clause + ")"
		args = append(args, params...)
	}
	if raw := q.Get("points"); raw != "" {
		points := strings.Split(raw, ",")
		if len(points) > 64 {
			http.Error(w, "too many points", 400)
			return
		}
		where += " AND name IN (" + strings.TrimSuffix(strings.Repeat("?,", len(points)), ",") + ")"
		for _, point := range points {
			args = append(args, strings.TrimSpace(point))
		}
	}
	for key, values := range q {
		if strings.HasPrefix(key, "tag.") && len(values) > 0 {
			if !wt.ValidTag(key[4:]) {
				http.Error(w, "invalid tag", 400)
				return
			}
			path := "$.Tags." + key[4:]
			where += " AND JSON_UNQUOTE(JSON_EXTRACT(extra,?))=?"
			args = append(args, path, values[0])
		}
	}
	if v := q.Get("q"); v != "" {
		where += " AND (instr(lower(message),lower(?))>0 OR instr(lower(JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Payload'))),lower(?))>0)"
		args = append(args, v, v)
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
	// Keep total, latest matching timestamp and page contents on one snapshot.
	key := newSummaryKey(r.URL.Query())
	tx, err := db.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		http.Error(w, "database unavailable", 503)
		return
	}
	defer tx.Rollback()
	var ceiling int64
	if raw := q.Get("ceiling"); raw != "" {
		var parseErr error
		ceiling, parseErr = strconv.ParseInt(raw, 10, 64)
		if parseErr != nil || ceiling < 0 {
			http.Error(w, "invalid ceiling", 400)
			return
		}
	} else if err := tx.QueryRowContext(r.Context(), "SELECT COALESCE(MAX(id),0) FROM events").Scan(&ceiling); err != nil {
		http.Error(w, "snapshot failed", 500)
		return
	}
	where += " AND id<=?"
	args = append(args, ceiling)
	var latest int64
	if err := tx.QueryRowContext(r.Context(), "SELECT COALESCE((SELECT at FROM events WHERE "+where+" ORDER BY at DESC,id DESC LIMIT 1),0)", args...).Scan(&latest); err != nil {
		http.Error(w, "latest query failed", 500)
		return
	}
	where += " AND at>=? AND at<?"
	args = append(args, lo, hi)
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
	var summary logSummary
	sql := "SELECT * FROM events WHERE " + where + " ORDER BY at DESC,id DESC"
	if k == "log" {
		if q.Get("order") == "asc" {
			sql = "SELECT * FROM events WHERE " + where + " ORDER BY at ASC,id ASC"
		}
		key.ceiling = ceiling
		summary, err = key.read(r.Context(), tx, where, args, lo, hi, step)
		if err != nil {
			http.Error(w, "summary failed", 500)
			return
		}
		total.Count = summary.Count
		if offset >= int64(total.Count) {
			sql += " LIMIT 0"
		} else if offset >= 800 {
			order, reverse := " DESC", " ASC"
			if q.Get("order") == "asc" {
				order, reverse = reverse, order
			}
			scan := order
			limit := min(int64(80), int64(total.Count)-offset)
			if tail := int64(total.Count) - offset - limit; tail < offset {
				offset, scan = tail, reverse
			}
			sql = "SELECT e.* FROM (SELECT id FROM events WHERE " + where + " ORDER BY at" + scan + ",id" + scan + " LIMIT ? OFFSET ?) page_ids JOIN events e ON e.id=page_ids.id ORDER BY e.at" + order + ",e.id" + order
			args = append(args, limit, offset)
		} else {
			sql += " LIMIT 80 OFFSET ?"
			args = append(args, offset)
		}
	}
	res, err := tx.QueryContext(r.Context(), sql, args...)
	if err != nil {
		http.Error(w, "query failed", 500)
		return
	}
	defer res.Close()
	for res.Next() {
		e, err := scanEvent(res)
		if err != nil {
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
	if err := tx.Commit(); err != nil {
		http.Error(w, "read interrupted", 500)
		return
	}
	if k == "log" {
		reply(w, map[string]any{"total": total, "rows": rows, "ceiling": strconv.FormatInt(ceiling, 10), "summary": summary, "groups": []Stats{}, "series": []Stats{}, "rules": rr, "latest": latest, "services": projects[p], "step": step})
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
	reply(w, map[string]any{"total": total, "rows": rows, "ceiling": strconv.FormatInt(ceiling, 10), "groups": list, "series": series, "rules": rr, "latest": latest, "services": projects[p], "step": step})
}
