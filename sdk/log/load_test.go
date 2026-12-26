//go:build go1.21

package log

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"sort"
	"sync"
	"testing"
	"time"
)

// TestBurst measures producer latency separately from asynchronous delivery.
// The sink is ephemeral so load tests never add monitoring data to a user project.
func TestBurst(t *testing.T) {
	if testing.Short() || os.Getenv("WT_LOAD") != "1" {
		t.Skip()
	}
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.Copy(io.Discard, r.Body); w.WriteHeader(204) }))
	defer sink.Close()
	offline := httptest.NewServer(http.NotFoundHandler())
	offline.Close()
	for _, mode := range []string{"slog-discard", "http", "offline"} {
		t.Run(mode, func(t *testing.T) {
			const workers = 16
			const each = 2000
			const total = each * workers
			samples := make([]time.Duration, total)
			endpoint := sink.URL
			if mode == "offline" {
				endpoint = offline.URL
			}
			c := New(Config{Endpoint: endpoint, Capacity: 32768})
			logger := c.FromContext(context.Background())
			base := slog.New(slog.NewJSONHandler(io.Discard, nil))
			var wg sync.WaitGroup
			start := time.Now()
			for i := 0; i < workers; i++ {
				wg.Add(1)
				go func(i int) {
					defer wg.Done()
					for j := 0; j < each; j++ {
						t0 := time.Now()
						if mode == "slog-discard" {
							base.Info(fmt.Sprintf("scheduler %d start", i))
						} else {
							logger.Infof("scheduler %d start", i)
						}
						samples[i*each+j] = time.Since(t0)
					}
				}(i)
			}
			wg.Wait()
			duration := time.Since(start)
			c.Close()
			elapsed := time.Since(start)
			if mode == "http" && c.Dropped() != 0 {
				t.Error("burst dropped")
			}
			sort.Slice(samples, func(i, j int) bool { return samples[i] < samples[j] })
			t.Logf("attempts=%d producer/s=%.0f p99=%s dropped=%d drain=%s", total, float64(total)/duration.Seconds(), samples[total*99/100-1], c.Dropped(), elapsed)
		})
	}
}
