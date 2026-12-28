package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/migrations"
)

func apiCall(t *testing.T, method, path, body string, want int) string {
	t.Helper()
	req := httptest.NewRequest(method, "http://localhost:8788/api/"+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	routes().ServeHTTP(w, req)
	if w.Code != want {
		t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
	}
	return w.Body.String()
}
func TestCanonicalSource(t *testing.T) {
	isolatedStore(t)
	e := event(1000, "old")
	e.Project = "ZTimer"
	e.Service = "xtimer"
	if _, err := repo.Write([]wt.Event{e}, "", nil); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		"INSERT INTO rules VALUES('ZTimer','xtimer','demo','500'),('ZTimer','ztimer','demo','500')",
		"INSERT INTO alarm_rules(project,service,indicator,minutes_window) VALUES('ZTimer','xtimer','p99',1)",
		"INSERT INTO alarm_history(project,service) VALUES('ZTimer','xtimer')",
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := migrations.MigrateZTimer(orm); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"events", "rules", "alarm_rules", "alarm_history"} {
		var n int
		if err := db.QueryRow("SELECT count(*) FROM " + table + " WHERE project='ZTimer' AND service='ztimer'").Scan(&n); err != nil || n != 1 {
			t.Fatal(table, n, err)
		}
	}
	e.Message = "legacy"
	send(t, []wt.Event{e}, "legacy", 204)
	e.Service = "ztimer"
	e.Message = "current"
	send(t, []wt.Event{e}, "current", 204)
	e.Service = "untrusted-name"
	send(t, []wt.Event{e}, "invalid", 400)
	diag := apiCall(t, "GET", "diagnostics?project=ZTimer", "", 200)
	if strings.Contains(diag, "untrusted-name") || !strings.Contains(diag, "unknown service") || !strings.Contains(diag, "accepted") {
		t.Fatal(diag)
	}
	for _, path := range []string{"query?kind=log&service=xtimer", "traces?trace=standalone", "query?kind=log&service=ztimer"} {
		var result output
		raw := apiCall(t, "GET", path+"&project=ZTimer&from=1&to=2000", "", 200)
		if json.Unmarshal([]byte(raw), &result) != nil || len(result.Rows) != 3 || strings.Contains(raw, "xtimer") {
			t.Fatal(raw)
		}
	}
}
func TestLegacyDebugGrant(t *testing.T) {
	h := routes()
	for _, v := range []struct{ method, service, body string }{
		{"POST", "ztimer", `{"Minutes":1,"User":"probe"}`},
		{"GET", "xtimer", ""},
		{"GET", "ztimer", ""},
	} {
		r := httptest.NewRequest(v.method, "http://localhost:8788/api/debug?project=ZTimer&service="+v.service, strings.NewReader(v.body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		var grants []wt.DebugRule
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &grants) != nil || len(grants) != 1 || grants[0].Service != v.service {
			t.Fatal(w.Code, w.Body.String())
		}
	}
}
func TestOutcomeTrace(t *testing.T) {
	isolatedStore(t)
	t.Setenv("WATCHTOWER_SAMPLE_PERCENT", "0")
	stop := simulatedSDK(t, "ZTimer", "ztimer")
	ctx, end := wt.StartOutcome(context.Background(), "in", "worker")
	wt.FromContext(ctx).Debugf("retained context")
	_, done := wt.Start(ctx, "out", "callback")
	done(context.DeadlineExceeded)
	end(wt.Outcome{Status: wt.Degraded, Business: wt.Failure, Reason: "password=private", HTTPStatus: 503})
	end(wt.Outcome{})
	_, cancel := wt.Start(context.Background(), "in", "aborted")
	cancel(context.Canceled)
	stop()
	q := fmt.Sprintf("&project=ZTimer&from=%d&to=%d", time.Now().UnixMilli()-60000, time.Now().UnixMilli()+1)
	raw := apiCall(t, "GET", "traces?status=DEGRADED&business=ERROR"+q, "", 200)
	if strings.Count(raw, "Trace") != 1 || !strings.Contains(raw, wt.Get(ctx).Trace) || !strings.Contains(raw, `"BusinessFailed":true`) {
		t.Fatal(raw)
	}
	raw = apiCall(t, "GET", "traces?trace="+wt.Get(ctx).Trace+q, "", 200)
	if !strings.Contains(raw, "retained context") || strings.Contains(raw, "private") || !strings.Contains(raw, "TIMEOUT") {
		t.Fatal(raw)
	}
	var result output
	raw = apiCall(t, "GET", "query?kind=in"+q, "", 200)
	if json.Unmarshal([]byte(raw), &result) != nil || result.Total.Count != 2 || result.Total.Success != 1 || result.Total.Inactive != 1 || result.Total.BusinessFailed != 1 || result.Total.Failed != 0 || result.Total.Degraded != 1 {
		t.Fatal(raw)
	}
	raw = apiCall(t, "GET", "query?kind=in&business=ERROR&status=DEGRADED"+q, "", 200)
	if json.Unmarshal([]byte(raw), &result) != nil || result.Total.Count != 1 {
		t.Fatal(raw)
	}
}
