package log

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOutcomeStates(t *testing.T) {
	for _, tc := range []struct {
		o      Outcome
		status string
		failed bool
	}{
		{Outcome{}, Success, false},
		{Outcome{Status: Degraded, Business: Failure}, Degraded, false},
		{Outcome{Status: Retry}, Retry, false},
		{Outcome{Status: Skipped}, Skipped, false},
		{Outcome{Err: context.Canceled}, Cancelled, false},
		{Outcome{Err: context.DeadlineExceeded}, Timeout, true},
		{Outcome{Err: Code("503")}, Failure, true},
	} {
		e := Event{}
		e.complete(tc.o)
		if e.Extra.Status != tc.status || e.Failed != tc.failed || !e.ValidFields() {
			t.Fatalf("bad outcome %+v", e)
		}
	}
	for _, o := range []Outcome{{Status: "bad"}, {Business: Timeout}, {HTTPStatus: 600}, {Reason: strings.Repeat("a", 513)}} {
		e := Event{}
		e.complete(o)
		if e.ValidFields() {
			t.Fatal("invalid outcome accepted", o)
		}
	}
}
func TestOptionalHeartbeat(t *testing.T) {
	received := make(chan Event, 16)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch []Event
		if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
			t.Error(err)
		}
		for _, e := range batch {
			received <- e
		}
		w.WriteHeader(204)
	}))
	defer srv.Close()
	c := New(Config{Project: "ZTimer", Service: "ztimer", Endpoint: srv.URL, HeartbeatInterval: time.Minute})
	c.Heartbeat("scheduler")
	c.Heartbeat(strings.Repeat("a", 129))
	c.Close()
	if c.Dropped() != 1 || len(received) != 2 {
		t.Fatal(c.Dropped(), len(received))
	}
	for _, name := range []string{"sdk", "scheduler"} {
		if e := <-received; e.Name != name || e.Kind != "heartbeat" {
			t.Fatal(e)
		}
	}
	c = New(Config{Endpoint: srv.URL, LogsOnly: true, HeartbeatInterval: time.Second})
	c.Heartbeat("ignored")
	c.Close()
	if len(received) != 0 {
		t.Fatal("logs-only heartbeat")
	}
}
func TestInvalidTimingAndDecision(t *testing.T) {
	e := Event{Kind: "task", Name: "started", Fields: Fields{Task: "t"}}
	e.Extra.Payload = []byte(`{"Scheduled":1,"Occurred":2}`)
	if e.ValidAnalysis() {
		t.Fatal("start requires an attempt ID")
	}
	e.Kind = "rag"
	for _, raw := range []string{
		`{"Decision":{"Source":"bypass","Routes":[{"Name":"vector","Status":"SUCCESS"}]}}`,
		`{"Decision":{"Source":"document","AfterDedup":1,"Routes":[{"Name":"vector","Hits":1,"Status":"SUCCESS"}],"SelectedBy":["other"]},"Candidates":[{"ID":"a","Selected":true}]}`,
		`{"Decision":{"Source":"fallback","Routes":[{"Name":"vector","Status":"SKIPPED"}]}}`,
	} {
		e.Extra.Payload = []byte(raw)
		if e.ValidAnalysis() {
			t.Fatal(raw)
		}
	}
}
