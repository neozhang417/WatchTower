package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
	wt "watchtower.local/sdk/log"
)

var db *sql.DB
var projects = map[string][]string{"InterviewAgent": {"rag", "backend", "frontend"}, "ZTimer": {"ztimer"}, "WatchTower": {"server"}}

func valid(p, s string) bool {
	for _, v := range projects[p] {
		if v == s {
			return true
		}
	}
	return false
}

func write(events []wt.Event, token string, checkpoint func(*sql.Tx) error) error {
	return persist(events, token, checkpoint, false)
}
func persist(events []wt.Event, token string, checkpoint func(*sql.Tx) error, external bool) error {
	defer writes.observe(time.Now())
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if token != "" {
		r, err := tx.Exec("INSERT IGNORE INTO batches VALUES(?,?)", token, time.Now().UnixMilli())
		if err != nil {
			return err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return nil
		}
	}
	if len(events) > 0 {
		args := make([]any, 0, 19*len(events))
		for _, e := range events {
			e.Redact()
			extra, err := json.Marshal(e.Extra)
			if err != nil {
				return err
			}
			args = append(args, e.Project, e.Service, e.Kind, e.At, e.Name, e.Level, e.Message, e.Trace, e.Span, e.Parent, e.User, e.Agent, e.Function, e.Resource, e.Task, e.Code, e.Value, e.Failed, string(extra))
		}
		vals := strings.TrimSuffix(strings.Repeat("(NULL,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?),", len(events)), ",")
		if _, err = tx.Exec("INSERT INTO events VALUES "+vals, args...); err != nil {
			return err
		}
	}
	if err := markIncidents(tx, events); err != nil {
		return err
	}
	if checkpoint != nil {
		if err = checkpoint(tx); err != nil {
			return err
		}
	}
	err = tx.Commit()
	if err == nil && external {
		inserted.Add(uint64(len(events)))
	}
	for _, e := range events {
		if e.Kind == "log" {
			invalidateSummaries()
			break
		}
	}
	return err
}
func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}
func validLevel(l string) bool {
	switch l {
	case "DEBUG", "INFO", "WARN", "ERROR":
		return true
	}
	return false
}
func ingest(w http.ResponseWriter, r *http.Request) {
	var es []wt.Event
	token := r.Header.Get("X-Batch")
	if len(token) > 128 {
		reject(w, wt.Event{}, "invalid batch ID", 400)
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20))
	if dec.Decode(&es) != nil || dec.Decode(new(any)) != io.EOF || len(es) > 512 || len(es) == 0 {
		reject(w, wt.Event{}, "invalid batch", 400)
		return
	}
	for i := range es {
		e := &es[i]
		e.Service = canonical(e.Project, e.Service)
		if len(e.Extra.Payload) > 0 {
			data, err := wt.CleanPayload(e.Extra.Payload)
			if err != nil {
				reject(w, *e, "invalid payload", 400)
				return
			}
			e.Extra.Payload = data
		}
		e.PrepareAnalysis()
		if reason := invalidReason(*e); reason != "" {
			reject(w, *e, reason, 400)
			return
		}
	}
	received.Add(uint64(len(es)))
	if err := persist(es, token, nil, true); err != nil {
		writeFailures.Add(1)
		log.Print(err)
		reject(w, es[0], "storage unavailable", 503)
		return
	}
	seen := map[[2]string]bool{}
	for _, e := range es {
		key := [2]string{e.Project, e.Service}
		if !seen[key] {
			noteBatch(e, "accepted")
			seen[key] = true
		}
	}
	w.WriteHeader(204)
}

var allowed = map[string]bool{"heartbeat": true, "task": true, "wait": true, "rag": true, "llm": true, "in": true, "agent": true, "function": true, "out": true, "metric": true, "resource": true, "log": true}

type Rule struct{ Project, Service, Name, Code string }

func rules(project string) []Rule {
	a := []Rule{}
	rows, err := db.Query("SELECT * FROM rules WHERE project=?", project)
	if err != nil {
		return a
	}
	defer rows.Close()
	for rows.Next() {
		var x Rule
		if rows.Scan(&x.Project, &x.Service, &x.Name, &x.Code) == nil && valid(x.Project, x.Service) {
			a = append(a, x)
		}
	}
	return a
}
func rule(w http.ResponseWriter, r *http.Request) {
	var x struct {
		Rule
		Codes []string
	}
	errDecode := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&x)
	x.Service = canonical(x.Project, x.Service)
	if errDecode != nil || !valid(x.Project, x.Service) || x.Name == "" || utf8.RuneCountInString(x.Name) > 384 || wt.Redact(x.Name) != x.Name {
		http.Error(w, "invalid rule", 400)
		return
	}
	if len(x.Codes) == 0 {
		x.Codes = []string{x.Code}
	}
	if len(x.Codes) > 64 {
		http.Error(w, "too many codes", 400)
		return
	}
	for _, code := range x.Codes {
		if strings.TrimSpace(code) == "" || utf8.RuneCountInString(code) > 128 || wt.Redact(code) != code {
			http.Error(w, "invalid code", 400)
			return
		}
	}
	q := "INSERT IGNORE INTO rules VALUES(?,?,?,?)"
	if r.Method == "DELETE" {
		q = "DELETE FROM rules WHERE project=? AND service=? AND name=? AND code=?"
	}
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		http.Error(w, "busy", 503)
		return
	}
	defer tx.Rollback()
	for _, code := range x.Codes {
		if _, err = tx.ExecContext(r.Context(), q, x.Project, x.Service, x.Name, code); err != nil {
			http.Error(w, "busy", 503)
			return
		}
	}
	if tx.Commit() != nil {
		http.Error(w, "busy", 503)
		return
	}
	reply(w, rules(x.Project))
}
func routes() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /api/services", func(w http.ResponseWriter, r *http.Request) {
		services, ok := projects[r.URL.Query().Get("project")]
		if !ok {
			http.Error(w, "unknown project", 400)
			return
		}
		reply(w, services)
	})
	debug := &debugStore{}
	for _, method := range []string{"GET", "POST", "DELETE"} {
		m.HandleFunc(method+" /api/debug", debug.serve)
	}
	for _, method := range []string{"GET", "POST", "PATCH", "DELETE"} {
		m.HandleFunc(method+" /api/alerts", alerts)
	}
	m.HandleFunc("GET /api/scene", scene)
	m.HandleFunc("GET /api/incidents", incidents)
	m.HandleFunc("GET /api/diagnostics", diagnostics)
	m.HandleFunc("GET /api/analysis", analysis)
	m.HandleFunc("GET /api/traces", traces)
	m.HandleFunc("GET /api/context", surrounding)
	m.HandleFunc("GET /api/projects", func(w http.ResponseWriter, r *http.Request) {
		names := make([]string, 0, len(projects))
		for p := range projects {
			names = append(names, p)
		}
		sort.Strings(names)
		reply(w, names)
	})
	m.HandleFunc("POST /api/ingest", ingest)
	m.HandleFunc("POST /api/rules", rule)
	m.HandleFunc("DELETE /api/rules", rule)

	m.HandleFunc("GET /api/query", query)
	m.Handle("/", http.FileServer(http.Dir("web/dist")))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Host, "localhost:") && !strings.HasPrefix(r.Host, "127.0.0.1:") {
			http.Error(w, "local only", 403)
			return
		}
		if r.Method != "GET" && (strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host)) {
			http.Error(w, "invalid origin", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/") {
			defer queries.observe(time.Now())
		}
		if q := r.URL.Query(); r.URL.Path != "/api/debug" && q.Get("service") != canonical(q.Get("project"), q.Get("service")) {
			q.Set("service", canonical(q.Get("project"), q.Get("service")))
			r.URL.RawQuery = q.Encode()
		}
		m.ServeHTTP(w, r)
	})
}
func main() {
	for k, v := range map[string]*int{"WT_INCIDENT_DAYS": &sampleDays, "WT_INCIDENT_SAMPLES": &sampleCount} {
		if raw := os.Getenv(k); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || n > 365 || k == "WT_INCIDENT_SAMPLES" && n > 20 {
				log.Fatal("invalid " + k)
			}
			*v = n
		}
	}
	if raw := os.Getenv("WT_EXTRA_PROJECTS"); raw != "" {
		var extra map[string][]string
		if json.Unmarshal([]byte(raw), &extra) != nil {
			log.Fatal("invalid WT_EXTRA_PROJECTS")
		}
		for p, services := range extra {
			if projects[p] != nil || len(p) == 0 || len(p) > 48 || len(services) == 0 {
				log.Fatal("invalid or duplicate project")
			}
			for _, service := range services {
				if len(service) == 0 || len(service) > 48 || service == "WSL" {
					log.Fatal("invalid service")
				}
			}
			projects[p] = services
		}
	}
	os.MkdirAll("data", 0700)
	if err := setup(); err != nil {
		log.Fatal(err)
	}
	go func() {
		for {
			if err := expireEvents(time.Now().UnixMilli()); err != nil {
				log.Print("event retention: ", err)
			}
			invalidateSummaries()
			db.Exec("DELETE FROM alarm_history WHERE at<?", time.Now().AddDate(0, 0, -30).UnixMilli())
			db.Exec("DELETE FROM batches WHERE ts<?", time.Now().Add(-24*time.Hour).UnixMilli())
			time.Sleep(time.Hour)
		}
	}()

	go sample()
	go watchAlerts()
	addr := "127.0.0.1:8787"
	if os.Getenv("WT_PORT") == "8788" {
		addr = "127.0.0.1:8788"
	}
	s := http.Server{Addr: addr, Handler: routes(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second}
	fmt.Println("Watchtower", addr)
	log.Fatal(s.ListenAndServe())
}
