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
