package main

import (
	"net/http"
	"sort"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
	wt "watchtower.local/sdk/log"
)

var received, inserted, writeFailures atomic.Uint64

type latencies struct {
	sync.Mutex
	data []float64
	next int
}

var writes, queries latencies

func (s *latencies) observe(start time.Time) {
	s.Lock()
	defer s.Unlock()
	ms := float64(time.Since(start)) / 1e6
	if len(s.data) < 1024 {
		s.data = append(s.data, ms)
	} else {
		s.data[s.next] = ms
		s.next = (s.next + 1) % 1024
	}
}
func (s *latencies) p99() float64 {
	s.Lock()
	data := append([]float64{}, s.data...)
	s.Unlock()
	if len(data) == 0 {
		return 0
	}
	sort.Float64s(data)
	return data[(len(data)*99-1)/100]
}
func runtimeSample(previous *[2]uint64, dt float64) map[string]float64 {
	m := wt.Runtime(db)
	now := [2]uint64{received.Load(), inserted.Load()}
	if dt >= 1 {
		m["Received /s"] = float64(now[0]-previous[0]) / dt
		m["Inserted /s"] = float64(now[1]-previous[1]) / dt
	}
	*previous = now
	m["Write failures"] = float64(writeFailures.Load())
	m["Write P99 ms"] = writes.p99()
	m["Query P99 ms"] = queries.p99()
	var bytes float64
	if db.QueryRow("SELECT COALESCE(SUM(data_length+index_length),0) FROM information_schema.tables WHERE table_schema=DATABASE()").Scan(&bytes) == nil {
		m["Database MiB"] = bytes / 1048576
	}
	return m
}

func analysis(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, k := q.Get("project"), q.Get("kind")
	lo, e1 := strconv.ParseInt(q.Get("from"), 10, 64)
	hi, e2 := strconv.ParseInt(q.Get("to"), 10, 64)
	if projects[p] == nil || e1 != nil || e2 != nil || lo < 0 || hi <= lo || hi-lo > 366*86400000 {
		http.Error(w, "invalid scope", 400)
		return
	}
	if k == "task" {
		taskAnalysis(w, r, p, lo, hi)
		return
	}
	where := "project=? AND at>=? AND at<?"
	args := []any{p, lo, hi}
	if p == "ZTimer" {
		where += " AND service='ztimer'"
	}
	for _, col := range []string{"user", "agent", "name", "service", "trace"} {
		if v := q.Get(col); v != "" {
			where += " AND " + col + "=?"
			args = append(args, v)
		}
	}
	session := "JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Session'))"
	if v := q.Get("session"); v != "" {
		where += " AND " + session + "=?"
		args = append(args, v)
	}
	if k == "sessions" {
		rows, err := db.QueryContext(r.Context(), "SELECT "+session+",CAST(COALESCE(JSON_EXTRACT(extra,'$.Round'),0) AS UNSIGNED), trace, MIN(at),MAX(at),MAX(failed OR level='ERROR'),COUNT(*),"+degradedSQL+","+businessErrorSQL+" FROM events WHERE "+where+" AND trace<>'' AND "+session+"<>'' GROUP BY 1,2,3 ORDER BY 5 DESC LIMIT 501", args...)
		if err != nil {
			http.Error(w, "sessions failed", 500)
			return
		}
		defer rows.Close()
		type turn struct {
			Session, Trace                   string
			Round, Start, End, Count         int64
			Failed, Degraded, BusinessFailed bool
		}
		list := []turn{}
		for rows.Next() {
			var x turn
			if rows.Scan(&x.Session, &x.Round, &x.Trace, &x.Start, &x.End, &x.Failed, &x.Count, &x.Degraded, &x.BusinessFailed) != nil {
				http.Error(w, "decode failed", 500)
				return
			}
			list = append(list, x)
		}
		if rows.Err() != nil {
			http.Error(w, "read failed", 500)
			return
		}
		reply(w, map[string]any{"rows": list[:min(500, len(list))], "truncated": len(list) > 500})
		return
	}
	if k != "llm" && k != "rag" && k != "wait" && k != "runtime" {
		http.Error(w, "bad kind", 400)
		return
	}
	limit := 5000
	if k == "runtime" {
		limit = 20000
		k = "resource"
		where += " AND service<>'WSL'"
	}
	rows, err := db.QueryContext(r.Context(), "SELECT * FROM events WHERE "+where+" AND kind=? ORDER BY at DESC,id DESC LIMIT ?", append(args, k, limit+1)...)
	if err != nil {
		http.Error(w, "analysis failed", 500)
		return
	}
	defer rows.Close()
	list := []Row{}
	limited := false
	budget := 16 << 20
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			http.Error(w, "decode failed", 500)
			return
		}
		budget -= len(e.Extra.Payload) + len(e.Message)
		if len(list) >= limit || budget < 0 {
			limited = true
			break
		}
		list = append(list, e)
	}
	if rows.Err() != nil {
		http.Error(w, "read failed", 500)
		return
	}
	reply(w, map[string]any{"rows": list, "truncated": limited})
}
