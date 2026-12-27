package log

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestTailAndTransport(t *testing.T) {
	var mu sync.Mutex
	var received []Event
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch []Event
		if err := json.NewDecoder(r.Body).Decode(&batch); err != nil {
			t.Error(err)
		}
		mu.Lock()
		received = append(received, batch...)
		mu.Unlock()
	}))
	defer sink.Close()
	c := New(Config{Endpoint: sink.URL, Project: "WatchTower", Service: "server", Sampling: &Sampling{Percent: 0, Slow: time.Second}})
	global.Store(c)
	defer global.Store(nil)
	for _, name := range []string{"normal", "failed", "zero", "debug"} {
		ctx, end := Start(Session(context.Background(), "demo", 1), "agent", name)
		FromContext(ctx).Debugf("snapshot")
		switch name {
		case "failed":
			end(Code("TIMEOUT"))
		case "zero":
			if err := RecordRAG(ctx, "BM25", Retrieval{}); err != nil {
				t.Fatal(err)
			}
			end(nil)
		case "debug":
			Retain(ctx)
			end(nil)
		default:
			end(nil)
		}
		end(nil)
	}
	downstream := httptest.NewServer(HTTP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(503)
	})))
	defer downstream.Close()
	ctx, end := Start(context.Background(), "in", "root")
	req, _ := http.NewRequestWithContext(ctx, "GET", downstream.URL+"/api", nil)
	resp, err := (&http.Client{Transport: Transport{}}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	end(nil)
	c.ReportRuntime("demo", nil)
	c.Close()
	mu.Lock()
	defer mu.Unlock()
	debug := map[string]int{}
	calls := 0
	var parent, child Event
	runtime := false
	for _, e := range received {
		if e.Message == "snapshot" {
			debug[e.Agent]++
		}
		if e.Kind == "agent" {
			calls++
		}
		if e.Kind == "out" {
			parent = e
		}
		if e.Kind == "in" && e.Name != "root" {
			child = e
		}
		if e.Name == "Goroutines" {
			runtime = true
		}
	}
	if calls != 4 || len(debug) != 3 || debug["normal"] != 0 || !runtime || parent.Trace == "" || parent.Trace != child.Trace || child.Parent != parent.Span || parent.Parent != Get(ctx).Span || c.buffered.Load() != 0 || c.SampledOut() == 0 {
		t.Fatal(debug, calls, parent, child)
	}
}
