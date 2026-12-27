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

func TestIncidentLevelBoundaries(t *testing.T) {
	for _, tc := range []struct {
		level                    string
		disabled, logsOnly       bool
		normal, failed, incident int
	}{
		{"INFO", false, false, 0, 1, 1},
		{"DEBUG", false, false, 1, 1, 0},
		{"OFF", false, false, 0, 0, 0},
		{"INFO", true, false, 0, 0, 0},
		{"INFO", false, true, 0, 1, 1},
	} {
		t.Run(tc.level, func(t *testing.T) {
			var mu sync.Mutex
			var rows []Event
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var batch []Event
				if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
					t.Error(err)
				}
				mu.Lock()
				rows = append(rows, batch...)
				mu.Unlock()
			}))
			defer srv.Close()
			c := New(Config{Project: "WatchTower", Service: "server", Level: tc.level, Endpoint: srv.URL, IncidentDebug: !tc.disabled, LogsOnly: tc.logsOnly})

			for _, name := range []string{"normal", "failure"} {
				ctx, end := c.Start(context.Background(), "agent", name)
				logger := FromContext(ctx)
				logger.Debugf("before")
				if name == "normal" {
					end(nil)
				} else {
					end(Code("bad"))
				}
				if tc.level != "DEBUG" {
					logger.Debugf("late")
				}
			}
			c.Close()
			mu.Lock()
			defer mu.Unlock()
			n, f, i := 0, 0, 0
			for _, e := range rows {
				if e.Message == "late" || tc.logsOnly && e.Kind != "log" {
					t.Fatal(e)
				}
				if e.Level == "DEBUG" {
					if e.Agent == "normal" {
						n++
					} else {
						f++
					}
					if e.Extra.IncidentOnly {
						i++
					}
				}
			}
			if n != tc.normal || f != tc.failed || i != tc.incident || c.buffered.Load() != 0 {
				t.Fatal(n, f, i)
			}
		})
	}
}

func TestCriticalOverflowUsesFreeSlots(t *testing.T) {
	// Suspend the sender by constructing the queue in isolation.
	c := &Client{normal: newQueue(4), critical: make(chan *Event, 1)}
	for i := 0; i < 5; i++ {
		c.publish(Event{Kind: "agent", Failed: true})
	}
	if c.Dropped() != 0 || len(c.critical) != 1 || c.normal.tail.Load() != 4 {
		t.Fatal("unnecessary loss", c.Dropped())
	}
	c.release(<-c.critical)
	for i := 0; i < 4; i++ {
		c.release(c.normal.pop())
	}
	if c.queuedBytes.Load() != 0 {
		t.Fatal("byte budget leaked")
	}
}

func TestIncidentManifestAtBoundary(t *testing.T) {
	var mu sync.Mutex
	var rows []Event
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch []Event
		if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
			t.Error(err)
		}
		mu.Lock()
		rows = append(rows, batch...)
		mu.Unlock()
	}))
	defer srv.Close()
	c := New(Config{Endpoint: srv.URL, Level: "INFO", Sampling: &Sampling{}, LogsOnly: true})
	ctx, end := c.Start(context.Background(), "agent", "root")
	logger := FromContext(ctx)
	for i := 0; i < 256; i++ {
		logger.Debugf("buffered")
	}
	if err := RecordLLM(ctx, Usage{}); err == nil {
		t.Fatal("invalid model accepted")
	}
	logger.Errorf("exception")
	end(nil)
	c.Close()
	mu.Lock()
	defer mu.Unlock()
	var m *Capture
	for _, e := range rows {
		if e.Extra.Capture != nil {
			m = e.Extra.Capture
		}
	}
	if m == nil || m.Invalid != 1 || m.Expected != 258 || len(rows) != 258 || c.Dropped() != 0 {
		t.Fatalf("manifest=%+v rows=%d dropped=%d", m, len(rows), c.Dropped())
	}
}

func TestCloseDrainsSlowReceiver(t *testing.T) {
	// Force a healthy receiver to need more than two seconds to acknowledge
	// the full backlog, without exceeding the per-request timeout.
	var received atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch []Event
		if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
			t.Error(err)
			return
		}
		time.Sleep(230 * time.Millisecond)
		received.Add(int64(len(batch)))
	}))
	defer srv.Close()
	c := New(Config{Endpoint: srv.URL})
	logger := c.FromContext(context.Background())
	const count = 10 * 256
	for i := 0; i < count; i++ {
		logger.Infof("batch %d", i)
	}
	c.Close()
	if received.Load() != count || c.Dropped() != 0 || c.queuedBytes.Load() != 0 {
		t.Fatalf("received=%d dropped=%d queuedBytes=%d", received.Load(), c.Dropped(), c.queuedBytes.Load())
	}
}
