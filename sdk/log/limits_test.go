package log

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"
)

func TestEncodedBatchLimit(t *testing.T) {
	var seen, oversized atomic.Int64
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength > 8<<20 {
			oversized.Add(1)
			w.WriteHeader(413)
			return
		}
		var events []Event
		if json.NewDecoder(r.Body).Decode(&events) != nil {
			t.Error("invalid payload")
		}
		seen.Add(int64(len(events)))
	}))
	defer sink.Close()
	c := New(Config{Endpoint: sink.URL, Project: "InterviewAgent", Service: "rag"})
	l := c.FromContext(context.Background())
	msg := strings.Repeat("<&>", 5000)
	for n := 0; n < 128; n++ {
		l.Infof(msg)
	}
	c.Close()
	if oversized.Load() != 0 || seen.Load() != 128 || c.Dropped() != 0 {
		t.Fatalf("oversized=%d received=%d dropped=%d", oversized.Load(), seen.Load(), c.Dropped())
	}
}
func TestUnicodeBoundary(t *testing.T) {
	got := make(chan string, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var ev []Event
		if err := json.NewDecoder(r.Body).Decode(&ev); err != nil || len(ev) != 1 {
			t.Error("invalid record")
			return
		}
		got <- ev[0].Message
	}))
	defer s.Close()
	c := New(Config{Endpoint: s.URL})
	c.FromContext(context.Background()).Infof(strings.Repeat("检索", 3000))
	c.Close()
	select {
	case msg := <-got:
		if !utf8.ValidString(msg) || strings.Contains(msg, "�") || !strings.HasSuffix(msg, "…") {
			t.Error("truncated in middle of UTF-8 sequence")
		}
	default:
		t.Error("no record")
	}
}

func TestRedactionAndBatchIsolation(t *testing.T) {
	for _, s := range []string{"token=fixture", "Bearer fixture", "简历原文：fixture", `{"resume_text":"fixture"}`, "user:fixture@tcp(host)"} {
		if Redact(s) != "[敏感内容已隐藏]" {
			t.Error("unmasked fixture")
		}
	}
	received := make(chan []Event, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch []Event
		if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
			t.Error(err)
		}
		received <- batch
	}))
	defer server.Close()
	c := New(Config{Endpoint: server.URL})
	c.FromContext(With(context.Background(), Fields{Trace: strings.Repeat("x", 256)})).Infof("invalid")
	c.FromContext(With(context.Background(), Fields{User: "password=fixture"})).Write("info", "token=%s", "fixture")
	c.Close()
	if c.Dropped() != 1 || len(received) != 1 {
		t.Fatal(c.Dropped(), len(received))
	}
	events := <-received
	if len(events) != 1 || events[0].Message != "[敏感内容已隐藏]" || events[0].User != "[敏感内容已隐藏]" || events[0].Level != "INFO" {
		t.Fatal("unexpected wire record")
	}
}

func TestDisabledAllocations(t *testing.T) {
	c := New(Config{Level: "INFO"})
	defer c.Close()
	l := c.FromContext(context.Background())
	if n := testing.AllocsPerRun(1000, func() { l.Debugf("hits=%d", 3) }); n != 0 {
		t.Fatal(n)
	}
}
