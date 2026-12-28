package tests

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	wt "watchtower.local/sdk/log"
	store "watchtower.local/server/internal/repository/mysql"
)

func TestPlatformFeatures(t *testing.T) {
	isolatedStore(t)
	h := routes()
	api := func(method, path, body string, want int) string {
		r := httptest.NewRequest(method, "http://localhost:8788/api/"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	a := event(1000, "query check")
	a.Extra.Session = "session-test"
	a.Extra.Round = 2
	a.Extra.Payload = json.RawMessage(`{"hits":[{"score":0.7}],"n":9}`)
	b := a
	b.Kind = "in"
	b.Failed = true
	b.Value = 90
	c := a
	c.Kind = "rag"
	c.Name = "hybrid"
	c.Extra.Payload = json.RawMessage(`{"Candidates":[],"Millis":0}`)
	d := a
	d.Kind = "llm"
	d.Name = "model"
	d.Extra.Payload = json.RawMessage(`{"Model":"model","Input":10,"Output":5,"Millis":0}`)
	send(t, []wt.Event{a, b, c, d}, "features", 204)
	expr := `level=INFO AND payload.hits[0].score>=0.6 AND (user_id IN ("probe","test") OR message~"absent") AND NOT code="FAIL"`
	result := logs(t, 1, 2000, "expr="+url.QueryEscape(expr))
	if result.Total.Count != 1 {
		t.Fatal(result)
	}
	if logs(t, 1, 2000, "expr="+url.QueryEscape("payload.n > 10")).Total.Count != 0 {
		t.Fatal("range")
	}
	if !strings.Contains(api("GET", fmt.Sprintf("context?project=InterviewAgent&id=%d", result.Rows[0].ID), "", 200), "query check") {
		t.Fatal("context")
	}
	for _, kind := range []string{"sessions", "llm", "rag"} {
		if !strings.Contains(api("GET", "analysis?project=InterviewAgent&from=1&to=2000&kind="+kind, "", 200), "session-test") {
			t.Fatal(kind)
		}
	}
	for _, signal := range []string{"errorRate", "p99", "keyword", "zero"} {
		api("POST", "alerts?project=InterviewAgent", fmt.Sprintf(`{"Service":"rag","Signal":"%s","Minutes":1,"Threshold":0,"Keyword":"check"}`, signal), 204)
	}
	for i := 0; i < 2; i++ {
		if err := svc.Evaluate(2000); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Count(api("GET", "alerts?project=InterviewAgent", "", 200), "触发") != 4 {
		t.Fatal("trigger/dedupe")
	}
	if err := svc.Evaluate(time.Now().UnixMilli()); err != nil {
		t.Fatal(err)
	}
	if strings.Count(api("GET", "alerts?project=InterviewAgent", "", 200), "恢复") != 2 {
		t.Fatal("recover")
	}
}
func TestExpressionValidation(t *testing.T) {
	for _, raw := range []string{"project=x", "user=1;DELETE", "tag.!=1", "payload.x > abc", "(level=INFO", "message~\"[\""} {
		if _, _, err := store.Expression(raw); err == nil {
			t.Fatal(raw)
		}
	}
}
