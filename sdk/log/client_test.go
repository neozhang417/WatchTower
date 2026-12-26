package log

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestBatch(t *testing.T) {
	var count atomic.Int64
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var items []Event
		if json.NewDecoder(r.Body).Decode(&items) != nil {
			t.Error("bad JSON")
		}
		for _, e := range items {
			if e.User != "u" || e.Level != "DEBUG" {
				t.Error("lost fields")
			}
		}
		count.Add(int64(len(items)))
	}))
	defer s.Close()
	c := New(Config{Endpoint: s.URL, Level: "DEBUG"})
	l := c.FromContext(With(context.Background(), Fields{User: "u"}))
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				l.Debugf("task %d", j)
			}
		}()
	}
	wg.Wait()
	c.Close()
	if count.Load() != 1600 || c.Dropped() != 0 {
		t.Fatal(count.Load(), c.Dropped())
	}
}
func TestBackpressure(t *testing.T) {
	block := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-block; w.WriteHeader(503) }))
	defer server.Close()
	c := New(Config{Endpoint: server.URL, Capacity: 8})
	l := c.FromContext(context.Background())
	start := time.Now()
	for i := 0; i < 10000; i++ {
		l.Infof("busy")
	}
	close(block)
	if time.Since(start) > time.Second || c.Dropped() == 0 {
		t.Error("queue unbounded or blocked")
	}
	c.Close()
	if c.Dropped() != 10000 {
		t.Fatal(c.Dropped())
	}
}
func TestSpans(t *testing.T) {
	var got []Event
	var mu sync.Mutex
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		json.NewDecoder(r.Body).Decode(&got)
	}))
	defer s.Close()
	c := New(Config{Endpoint: s.URL})
	global.Store(c)
	defer global.Store(nil)
	ctx, end := Start(context.Background(), "agent", "Analyst")
	for i := 0; i < 5; i++ {
		_, done := Start(ctx, "function", "extract")
		done(nil)
	}
	end(nil)
	c.Close()
	mu.Lock()
	defer mu.Unlock()
	var a, b int
	for _, e := range got {
		switch e.Kind {
		case "agent":
			a++
		case "function":
			b++
			if e.Parent != Get(ctx).Span {
				t.Error("broken parent")
			}
		}
	}
	if a != 1 || b != 5 {
		t.Fatal(a, b)
	}
}
func BenchmarkDisabled(b *testing.B) {
	c := New(Config{})
	defer c.Close()
	l := c.FromContext(context.Background())
	b.ReportAllocs()
	b.RunParallel(func(p *testing.PB) {
		for p.Next() {
			l.Debugf("scheduler %d", 3)
		}
	})
}
