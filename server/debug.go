package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	wt "watchtower.local/sdk/log"
)

// Temporary grants intentionally disappear on restart.
type debugStore struct {
	mu    sync.Mutex
	rules []wt.DebugRule
}

func (d *debugStore) serve(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, svc := q.Get("project"), q.Get("service")
	if projects[p] == nil || (svc != "" && !valid(p, svc)) {
		http.Error(w, "invalid scope", 400)
		return
	}
	var request struct {
		User, Agent, Function string
		Minutes               int
	}
	if r.Method == "POST" {
		if svc == "" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&request) != nil || request.Minutes < 1 || request.Minutes > 60 {
			http.Error(w, "invalid debug request", 400)
			return
		}
		for _, v := range []*string{&request.User, &request.Agent, &request.Function} {
			*v = strings.TrimSpace(*v)
			if len(*v) > 256 || wt.Redact(*v) != *v || *v == "[敏感内容已隐藏]" {
				http.Error(w, "invalid target", 400)
				return
			}
		}
		if request.User == "" && request.Agent == "" && request.Function == "" {
			http.Error(w, "missing target", 400)
			return
		}
	}
	now := time.Now()
	d.mu.Lock()
	kept := d.rules[:0]
	for _, rule := range d.rules {
		if rule.Expires <= now.UnixMilli() || (r.Method == "DELETE" && rule.Project == p && rule.Service == svc && rule.ID == q.Get("id")) {
			continue
		}
		kept = append(kept, rule)
	}
	d.rules = kept
	if r.Method == "POST" {
		if len(d.rules) >= 128 {
			d.mu.Unlock()
			http.Error(w, "too many active rules", 429)
			return
		}
		var id [12]byte
		if _, err := rand.Read(id[:]); err != nil {
			d.mu.Unlock()
			http.Error(w, "unavailable", 503)
			return
		}
		d.rules = append(d.rules, wt.DebugRule{ID: hex.EncodeToString(id[:]), Project: p, Service: svc, User: request.User, Agent: request.Agent, Function: request.Function, Expires: now.Add(time.Duration(request.Minutes) * time.Minute).UnixMilli()})
	}
	out := []wt.DebugRule{}
	for _, rule := range d.rules {
		if rule.Project == p && (svc == "" || rule.Service == svc) {
			out = append(out, rule)
		}
	}
	d.mu.Unlock()
	reply(w, out)
}

func scanEvent(rows *sql.Rows) (Row, error) {
	var e Row
	var extra []byte
	err := rows.Scan(&e.ID, &e.Project, &e.Service, &e.Kind, &e.At, &e.Name, &e.Level, &e.Message, &e.Trace, &e.Span, &e.Parent, &e.User, &e.Agent, &e.Function, &e.Resource, &e.Task, &e.Code, &e.Value, &e.Failed, &extra)
	if err == nil && len(extra) > 0 {
		err = json.Unmarshal(extra, &e.Extra)
	}
	return e, err
}

func traces(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, trace := q.Get("project"), q.Get("trace")
	lo, e1 := strconv.ParseInt(q.Get("from"), 10, 64)
	hi, e2 := strconv.ParseInt(q.Get("to"), 10, 64)
	if projects[p] == nil || e1 != nil || e2 != nil || lo < 0 || hi <= lo || hi-lo > 366*86400000 || len(trace) > 255 || trace == "[敏感内容已隐藏]" {
		http.Error(w, "invalid trace query", 400)
		return
	}
	where := "project=? AND at>=? AND at<? AND kind IN ('in','agent','function','out','log','rag','llm') AND trace NOT IN ('','[敏感内容已隐藏]')"
	args := []any{p, lo, hi}
	if p == "ZTimer" {
		where += " AND service='xtimer'"
	}
	if trace == "" {
		for _, col := range []string{"user", "agent", "func", "service"} {
			if v := q.Get(col); v != "" {
				where += " AND " + col + "=?"
				args = append(args, v)
			}
		}
		rows, err := db.QueryContext(r.Context(), "SELECT trace,MAX(at),MAX(failed OR level='ERROR') FROM events WHERE "+where+" GROUP BY trace ORDER BY MAX(at) DESC, trace LIMIT 50", args...)
		if err != nil {
			http.Error(w, "trace list failed", 500)
			return
		}
		defer rows.Close()
		type item struct {
			Trace  string
			At     int64
			Failed bool
		}
		list := []item{}
		for rows.Next() {
			var x item
			if rows.Scan(&x.Trace, &x.At, &x.Failed) != nil {
				http.Error(w, "decode failed", 500)
				return
			}
			list = append(list, x)
		}
		if rows.Err() != nil {
			http.Error(w, "query interrupted", 500)
			return
		}
		reply(w, list)
		return
	}
	rows, err := db.QueryContext(r.Context(), "SELECT * FROM events WHERE "+where+" AND trace=? ORDER BY at,id LIMIT 1001", append(args, trace)...)
	if err != nil {
		http.Error(w, "trace failed", 500)
		return
	}
	defer rows.Close()
	result := []Row{}
	truncated := false
	budget := 8 << 20
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			http.Error(w, "decode failed", 500)
			return
		}
		budget -= len(e.Message) + len(e.Extra.Payload)
		if len(result) == 1000 || budget < 0 {
			truncated = true
			break
		}
		result = append(result, e)
	}
	if rows.Err() != nil {
		http.Error(w, "query interrupted", 500)
		return
	}
	reply(w, map[string]any{"rows": result, "truncated": truncated})
}
