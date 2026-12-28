package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/database"
)

func TestReplayAfterRestart(t *testing.T) {
	isolatedStore(t)
	var online atomic.Bool
	var requests atomic.Int64
	h := routes()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if !online.Load() {
			// Commit without returning the acknowledgement.
			h.ServeHTTP(httptest.NewRecorder(), r)
			w.WriteHeader(503)
			return
		}
		h.ServeHTTP(w, r)
	}))
	defer srv.Close()
	cfg := wt.Config{Project: "InterviewAgent", Service: "rag", Endpoint: srv.URL, SpoolDir: t.TempDir()}
	c := wt.New(cfg)
	c.FromContext(context.Background()).Infof("replay")
	c.Close()
	if c.Pending() != 1 || c.Dropped() != 0 {
		t.Fatal(c.Pending(), c.Dropped())
	}
	online.Store(true)
	c = wt.New(cfg)
	deadline := time.Now().Add(4 * time.Second)
	for requests.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	c.Close()
	now := time.Now().UnixMilli()
	d := logs(t, now-60000, now+1, "")
	if requests.Load() != 3 || d.Total.Count != 1 || c.Pending() != 0 || c.Dropped() != 0 {
		t.Fatal(requests.Load(), d, c.Pending())
	}
}

func TestMonitoringRulesAndFields(t *testing.T) {
	isolatedStore(t)
	a := event(1000, "")
	a.Kind = "in"
	a.Name = "lookup"
	a.Level = ""
	a.Value = 10
	a.Extra.Tags = map[string]string{"region": "east", "token": "hidden"}
	b := a
	b.Failed = true
	b.Code = "TIMEOUT"
	b.Value = 100
	b.Extra.Retries = 2
	c := b
	c.Name = "other"
	c.Service = "backend"
	send(t, []wt.Event{a, b, c, event(1000, "log")}, "mixed", 204)
	h := routes()
	query := func(extra string) Stats {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:8788/api/query?project=InterviewAgent&kind=in&from=1&to=2000&group=tag.region&tag.region=east&points=lookup,other"+extra, nil))
		var out struct {
			Total  Stats
			Groups []Stats
		}
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || strings.Contains(w.Body.String(), "hidden") || len(out.Groups) != 1 || out.Groups[0].Label != "east" {
			t.Fatal(w.Body.String())
		}
		return out.Total
	}
	change := func(method string) {
		r := httptest.NewRequest(method, "http://localhost:8788/api/rules", strings.NewReader(`{"Project":"InterviewAgent","Service":"rag","Name":"lookup","Code":"TIMEOUT"}`))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			t.Fatal(w.Body.String())
		}
	}
	if s := query(""); s.Count != 3 || s.Timeouts != 2 || s.Retries != 4 || s.Failed != 2 || s.P99 != 100 {
		t.Fatal(s)
	}
	change("POST")
	if s := query(""); s.Ignored != 1 || s.Failed != 1 || s.Success != 1 || s.Avg != 55 {
		t.Fatal(s)
	}
	if s := query("&failed=1"); s.Count != 1 || s.Failed != 1 {
		t.Fatal(s)
	}
	if s := query("&exclude=TIMEOUT,OTHER"); s.Count != 1 || s.P95 != 10 {
		t.Fatal(s)
	}
	change("DELETE")
	if s := query(""); s.Failed != 2 || s.Ignored != 0 {
		t.Fatal(s)
	}
}

func TestLegacySchemaUpgrade(t *testing.T) {
	isolatedStore(t)
	// Recreate the previous column layout only in the disposable test database.
	send(t, []wt.Event{event(1000, "before upgrade")}, "before", 204)
	if _, err := db.Exec("ALTER TABLE watchtower_test.events DROP COLUMN extra"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("ALTER TABLE watchtower_test.alarm_rules DROP COLUMN created"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO alarm_rules(project,minutes_window) VALUES ('WatchTower', 15)"); err != nil {
		t.Fatal(err)
	}
	// Reading the old fields still works before initialization.
	var msg string
	if err := db.QueryRow("SELECT message FROM events").Scan(&msg); err != nil || msg != "before upgrade" {
		t.Fatal(msg, err)
	}
	if err := database.Apply(orm); err != nil {
		t.Fatal(err)
	}
	if err := database.Apply(orm); err != nil {
		t.Fatal(err)
	}
	var minutes, created int
	if err := db.QueryRow("SELECT minutes_window,created FROM alarm_rules").Scan(&minutes, &created); err != nil || minutes != 15 || created != 0 {
		t.Fatal(minutes, created, err)
	}
	send(t, []wt.Event{event(1001, "after upgrade")}, "after", 204)
	d := logs(t, 1000, 1002, "")
	if len(d.Rows) != 2 || d.Rows[1].Message != "before upgrade" {
		t.Fatal(d)
	}
}
