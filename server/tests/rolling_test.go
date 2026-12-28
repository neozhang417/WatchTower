package tests

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
	wt "watchtower.local/sdk/log"
)

// Exercise the HTTP handlers and real MySQL together. Fixed sample counts
// avoid hardware-specific latency assertions. Each ID occurs once per kind.
func TestRollingQueries(t *testing.T) {
	if os.Getenv("WT_ROLLING") != "1" {
		t.Skip("set WT_ROLLING=1")
	}
	for _, writers := range []int{1, 4} {
		t.Run(fmt.Sprintf("%d-writers", writers), func(t *testing.T) {
			isolatedStore(t)
			h := routes()
			batch := func(prefix string, n int, at int64) []wt.Event {
				es := make([]wt.Event, 0, n*2)
				for i := 0; i < n; i++ {
					e := event(at, "rolling")
					e.User = fmt.Sprintf("%s-%d", prefix, i)
					es = append(es, e)
					e.Kind = "in"
					e.Name = "local"
					e.Value = float64(i)
					es = append(es, e)
				}
				return es
			}
			for i := 0; i < 40; i++ {
				send(t, batch(fmt.Sprintf("seed-%d", i), 200, time.Now().UnixMilli()-100), "", 204)
			}
			// This batch ages out during the moving window; all other IDs remain.
			boundary := time.Now().UnixMilli() - 59000
			send(t, batch("edge", 200, boundary), "", 204)
			const rounds = 100
			stop := make(chan struct{})
			var once sync.Once
			var wg sync.WaitGroup
			finish := func() { once.Do(func() { close(stop); wg.Wait() }) }
			defer finish()
			durations := make([][]time.Duration, writers)
			start := time.Now()
			for i := 0; i < writers; i++ {
				wg.Add(1)
				go func(id int) {
					defer wg.Done()
					tick := time.NewTicker(50 * time.Millisecond)
					defer tick.Stop()
					for j := 0; j < 600; j++ {
						select {
						case <-stop:
							return
						case <-tick.C:
						}
						payload, err := json.Marshal(batch(fmt.Sprintf("w%d-%d", id, j), 32, time.Now().UnixMilli()))
						if err != nil {
							t.Error(err)
							return
						}
						before := time.Now()
						if post(h, payload, "") != 204 {
							t.Error("ingest failed")
							return
						}
						durations[id] = append(durations[id], time.Since(before))
					}
				}(i)
			}
			var logTimes, groupTimes []time.Duration
			var sawInside, sawOutside bool
			for j := 0; j < rounds; j++ {
				now := time.Now().UnixMilli()
				if now-60000 <= boundary {
					sawInside = true
				} else {
					sawOutside = true
				}
				before := time.Now()
				log := logs(t, now-60000, now+1, "")
				logTimes = append(logTimes, time.Since(before))
				if len(log.Rows) != 80 || log.Total.Count < 8000 || log.Summary.Count != log.Total.Count {
					t.Fatal("rolling log count", log.Total.Count)
				}
				edgeRows := 0
				if now-60000 <= boundary {
					edgeRows = 200
				}
				if (log.Total.Count-edgeRows)%32 != 0 {
					t.Fatal("stale rolling summary", log.Total.Count)
				}
				for i, r := range log.Rows {
					if r.At > now || i > 0 && (r.At > log.Rows[i-1].At || r.At == log.Rows[i-1].At && r.ID >= log.Rows[i-1].ID) {
						t.Fatal("unstable order")
					}
				}
				path := fmt.Sprintf("query?kind=in&project=InterviewAgent&group=user&from=%d&to=%d", now-60000, now+1)
				before = time.Now()
				raw := apiCall(t, "GET", path, "", 200)
				groupTimes = append(groupTimes, time.Since(before))
				var result struct {
					Total          Stats
					Groups, Series []Stats
				}
				if json.Unmarshal([]byte(raw), &result) != nil || len(result.Groups) != 200 || result.Total.Count < 8000 {
					t.Fatal("groups", len(result.Groups))
				}
				for i, g := range result.Groups {
					if i == 0 && strings.HasPrefix(g.Label, "edge-") != (now-60000 <= boundary) {
						t.Fatal("stale group", g)
					}
					if g.Count != 1 || i > 0 && g.Label <= result.Groups[i-1].Label {
						t.Fatal("bad top groups")
					}
				}
				var sum int
				for _, s := range result.Series {
					sum += s.Count
				}
				if sum != result.Total.Count {
					t.Fatal("missing time buckets")
				}
			}
			finish()
			if !sawInside || !sawOutside {
				t.Fatal("window did not move past edge")
			}
			var all []time.Duration
			for _, ds := range durations {
				if len(ds) == 0 {
					t.Fatal("no overlapping writes")
				}
				all = append(all, ds...)
			}
			elapsed := time.Since(start)
			n := 8200 + len(all)*32
			for _, kind := range []string{"log", "in"} {
				var got, distinct int
				if err := db.QueryRow("SELECT COUNT(*),COUNT(DISTINCT user) FROM events WHERE kind=?", kind).Scan(&got, &distinct); err != nil || got != n || distinct != n {
					t.Fatal(kind, n, got, distinct, err)
				}
			}
			t.Logf("%d unique groups, %.0f events/s over %s", n, float64(len(all)*64)/elapsed.Seconds(), elapsed)
			for label, ds := range map[string][]time.Duration{"log": logTimes, "group": groupTimes, "ingest64": all} {
				sort.Slice(ds, func(i, j int) bool { return ds[i] < ds[j] })
				q := func(p int) time.Duration { return ds[(len(ds)*p-1)/100].Round(time.Microsecond) }
				t.Logf("%s n=%d P50=%s P95=%s P99=%s", label, len(ds), q(50), q(95), q(99))
			}
		})
	}
}
