package log

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestSpoolBoundAndExpiry(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer srv.Close()
	cfg := Config{Endpoint: srv.URL, SpoolDir: t.TempDir(), SpoolBytes: 1}
	c := New(cfg)
	c.FromContext(context.Background()).Infof("too large")
	c.Close()
	if c.Pending() != 0 || c.Dropped() != 1 {
		t.Fatal(c.Pending(), c.Dropped())
	}
	cfg.SpoolBytes = 4096
	c = New(cfg)
	c.FromContext(context.Background()).Infof("password=fixture")
	c.Close()
	s := openSpool(cfg)
	if len(s.queue) != 1 || c.Pending() != 1 || c.Dropped() != 0 {
		t.Fatal(s)
	}
	b := s.queue[0]
	data, err := os.ReadFile(b.path)
	if err != nil || strings.Contains(string(data), "fixture") {
		t.Fatal("unmasked spool")
	}
	info, err := os.Stat(b.path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("unexpected permissions")
	}
	s.queue[0].at = time.Now().Add(-24 * time.Hour).UnixMilli()
	if !c.replay(s) || c.Pending() != 0 || c.Dropped() != 1 || s.used != 0 {
		t.Fatal("expired batch retained")
	}
}

func TestQueueWrap(t *testing.T) {
	q := newQueue(3)
	for i := 0; i < 10000; i++ {
		for j := 0; j < 3; j++ {
			if !q.push(&Event{At: int64(j)}) {
				t.Fatal("premature full")
			}
		}
		if q.push(&Event{}) {
			t.Fatal("capacity exceeded")
		}
		for j := 0; j < 3; j++ {
			if e := q.next(); e == nil || e.At != int64(j) {
				t.Fatal("out of order")
			}
		}
		if q.next() != nil {
			t.Fatal("duplicate")
		}
	}
}

func TestOfflineBurstReplay(t *testing.T) {
	if os.Getenv("WT_LOAD") != "1" {
		t.Skip()
	}
	var online atomic.Bool
	var received atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !online.Load() {
			w.WriteHeader(503)
			return
		}
		var batch []Event
		if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		received.Add(int64(len(batch)))
		w.WriteHeader(204)
	}))
	defer srv.Close()
	cfg := Config{Endpoint: srv.URL, SpoolDir: t.TempDir()}
	c := New(cfg)
	l := c.FromContext(context.Background())
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 2000; j++ {
				l.Infof("fixture %d", j)
			}
		}()
	}
	wg.Wait()
	deadline := time.Now().Add(10 * time.Second)
	for c.Pending() != 32000 && time.Now().Before(deadline) {
		time.Sleep(50 * time.Millisecond)
	}
	if c.Pending() != 32000 || c.Dropped() != 0 {
		c.Close()
		t.Fatal(c.Pending(), c.Dropped())
	}
	start := time.Now()
	online.Store(true)
	for c.Pending() != 0 && time.Since(start) < 50*time.Second {
		time.Sleep(50 * time.Millisecond)
	}
	c.Close()
	t.Logf("replayed=%d pending=%d dropped=%d elapsed=%v", received.Load(), c.Pending(), c.Dropped(), time.Since(start))
	if received.Load() != 32000 || c.Pending() != 0 || c.Dropped() != 0 {
		t.Fail()
	}
}
