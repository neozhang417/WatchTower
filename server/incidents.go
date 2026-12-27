package main

import (
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	wt "watchtower.local/sdk/log"
)

// Ignore volatile values, retaining the exact error code, service and call
// site as separate dimensions. Never use the raw text as a URL parameter.
var variableText = regexp.MustCompile(`(?i)[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}|\b[0-9a-f]{16,}\b|0x[0-9a-f]+|[0-9]{4}-[0-9]{2}-[0-9]{2}[T ][0-9:.+-]+Z?|[0-9]+(\.[0-9]+)?`)
var variableID = regexp.MustCompile(`(?i)\b((?:user|task|timer|request|trace|span|session|doc)[_-]?id)\s*[:=]\s*[^\s,;，]+`)

func normalized(s string) string {
	s = variableID.ReplaceAllString(s, "$1=?")
	return strings.Join(strings.Fields(variableText.ReplaceAllString(s, "#")), " ")
}
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "…"
}
func usableTrace(s string) bool { return s != "" && s == strings.TrimSpace(s) && s != hidden }
func exceptional(e wt.Event) bool {
	return !e.Extra.Completion && (e.Failed || e.Level == "ERROR" || e.Extra.Business == wt.Failure || e.Extra.Status == wt.Degraded)
}

type signature struct{ Service, Kind, Site, Class, Code, Pattern string }

func describe(e wt.Event) signature {
	site := e.Extra.Site
	if site == "" {
		site = e.Function
	}
	if site == "" {
		site = e.Agent
	}
	if e.Name != "" && e.Name != site {
		site = strings.TrimSpace(site + " " + normalized(e.Name))
	}
	class := e.Extra.ErrorType
	if class == "" {
		class = e.Extra.Status
	}
	if class == "" {
		class = "ERROR"
	}
	if e.Extra.Business == wt.Failure {
		class += " · 业务失败"
	}
	message := e.Extra.Reason
	if e.Kind == "log" {
		message = e.Message
	}
	return signature{e.Service, e.Kind, clip(site, 512), class, e.Code, clip(normalized(message), 512)}
}
func (s signature) id() string {
	raw, _ := json.Marshal(s)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

type example struct {
	Trace, Span, Message string
	At                   int64
}
type incident struct {
	signature
	ID           string
	Count, Users int
	First, Last  int64
	Trend        [12]int
	Examples     []example
	users        map[string]bool
}

func (g *incident) add(e wt.Event, lo, hi int64) {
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
	if usableTrace(e.Trace) {
		if len(g.Examples) == 1 && g.Examples[0].Trace == "" {
			g.Examples = nil
		}
	} else if len(g.Examples) > 0 {
		return
	}
	if len(g.Examples) >= sampleCount {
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
	sample := example{Message: clip(message, 1024), At: e.At}
	if usableTrace(e.Trace) {
		sample.Trace = e.Trace
		sample.Span = e.Span
	}
	g.Examples = append(g.Examples, sample)
}

func incidents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, svc := q.Get("project"), q.Get("service")
	lo, err1 := strconv.ParseInt(q.Get("from"), 10, 64)
	hi, err2 := strconv.ParseInt(q.Get("to"), 10, 64)
	if projects[p] == nil || svc != "" && !valid(p, svc) || err1 != nil || err2 != nil || lo < 0 || hi <= lo || hi-lo > 366*86400000 {
		http.Error(w, "invalid scope", 400)
		return
	}
	where := "project=? AND at>=? AND at<? AND (failed OR level='ERROR' OR " + businessSQL + "='ERROR' OR JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Status'))='DEGRADED')"
	args := []any{p, lo, hi}
	if svc != "" {
		where += " AND service=?"
		args = append(args, svc)
	}
	if p == "ZTimer" {
		where += " AND service='ztimer'"
	}
	// Most recent representatives first. Skip old SDK completion records only
	// when the corresponding measurement really exists (logs-only is valid).
	where += ` AND COALESCE(JSON_EXTRACT(extra,'$.Completion'),false)<>true AND NOT (
 kind='log' AND span<>'' AND name<>'' AND JSON_EXTRACT(extra,'$.Started') IS NOT NULL AND
 EXISTS(SELECT 1 FROM events c WHERE c.project=events.project AND c.service=events.service AND c.trace=events.trace AND c.span=events.span AND c.name=events.name AND c.kind IN ('agent','function','in','out') AND events.message LIKE CONCAT(c.kind,' % ms')))`
	rows, err := db.QueryContext(r.Context(), "SELECT * FROM events WHERE "+where+" ORDER BY at DESC,trace,id DESC LIMIT 100001", args...)
	if err != nil {
		http.Error(w, "incident query failed", 500)
		return
	}
	defer rows.Close()
	groups := map[signature]*incident{}
	count := 0
	limited := false
	for rows.Next() {
		if count == 100000 {
			limited = true
			break
		}
		count++
		row, err := scanEvent(rows)
		if err != nil {
			http.Error(w, "incident read failed", 500)
			return
		}
		e := row.Event
		if !exceptional(e) {
			continue
		}
		e.Redact()
		key := describe(e)
		if groups[key] == nil {
			groups[key] = &incident{signature: key, ID: key.id(), users: map[string]bool{}}
		}
		groups[key].add(e, lo, hi)
	}
	if rows.Err() != nil {
		http.Error(w, "incident read interrupted", 500)
		return
	}
	list := make([]*incident, 0, len(groups))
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
	page := num(q.Get("page"))
	if page < 0 || page > 1000 {
		http.Error(w, "invalid page", 400)
		return
	}
	offset := page * 100
	if offset < 0 || offset > int64(len(list)) {
		offset = int64(len(list))
	}
	reply(w, map[string]any{"rows": list[offset:min(offset+100, int64(len(list)))], "groups": len(list), "truncated": limited, "services": projects[p], "days": sampleDays, "samples": sampleCount})
}

// Retain references, not copies. All events for the same trace, including
// batches delivered out of order, stay available through the normal index.
var sampleCount = 5
var sampleDays = 30

const dayMs = int64(24 * time.Hour / time.Millisecond)

func markIncidents(tx *sql.Tx, events []wt.Event) error {
	type ref struct{ project, id, trace string }
	var keys []ref
	latest := map[ref]int64{}
	for _, e := range events {
		if !exceptional(e) || !usableTrace(e.Trace) {
			continue
		}
		e.Redact()
		if !usableTrace(e.Trace) {
			continue
		}
		k := ref{e.Project, describe(e).id(), e.Trace}
		if latest[k] == 0 {
			keys = append(keys, k)
		}
		latest[k] = max(latest[k], e.At)
	}
	if len(keys) == 0 {
		return nil
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.project != b.project {
			return a.project < b.project
		}
		if a.id != b.id {
			return a.id < b.id
		}
		return a.trace < b.trace
	})
	args := []any{}
	for _, k := range keys {
		args = append(args, k.project, k.id, k.trace, latest[k])
	}
	values := strings.TrimSuffix(strings.Repeat("(?,?,?,?),", len(keys)), ",")
	_, err := tx.Exec("INSERT INTO incident_refs(project,fingerprint,trace,last_seen) VALUES "+values+" AS incoming ON DUPLICATE KEY UPDATE last_seen=GREATEST(incident_refs.last_seen,incoming.last_seen)", args...)
	return err
}
func expireEvents(now int64) error {
	if _, err := db.Exec("DELETE FROM incident_refs WHERE last_seen<=?", now-int64(sampleDays)*dayMs); err != nil {
		return err
	}
	_, err := db.Exec(`DELETE i FROM incident_refs i JOIN (
 SELECT project,fingerprint,trace,ROW_NUMBER() OVER(PARTITION BY project,fingerprint ORDER BY last_seen DESC, trace) AS pos FROM incident_refs
 ) ranked USING(project,fingerprint,trace) WHERE ranked.pos>?`, sampleCount)
	if err != nil {
		return err
	}
	_, err = db.Exec(`DELETE FROM events WHERE
 (at<? OR (at<? AND kind='log' AND level='DEBUG' AND JSON_EXTRACT(extra,'$.IncidentOnly')=true))
 AND NOT EXISTS (SELECT 1 FROM incident_refs i WHERE i.project=events.project AND i.trace=events.trace AND CAST(i.trace AS BINARY)=CAST(events.trace AS BINARY))`, now-30*dayMs, now-dayMs)
	return err
}
