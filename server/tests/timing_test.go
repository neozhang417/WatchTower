package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/model"
)

func simulatedSDK(t *testing.T, p, s string) func() {
	t.Helper()
	srv := httptest.NewServer(routes())
	t.Cleanup(srv.Close)
	t.Setenv("WATCHTOWER_URL", srv.URL)
	t.Setenv("WATCHTOWER_DYNAMIC_DEBUG", "off")
	t.Setenv("WATCHTOWER_LOGS_ONLY", "")
	t.Setenv("WATCHTOWER_SPOOL_DIR", "")
	t.Setenv("WATCHTOWER_HEARTBEAT", "")
	close := wt.Init(p, s)
	t.Cleanup(close)
	return close
}

func TestRAGDecisionAndWait(t *testing.T) {
	isolatedStore(t)
	stop := simulatedSDK(t, "InterviewAgent", "rag")
	ctx, done := wt.Start(wt.Session(context.Background(), "session", 1), "agent", "planner")
	d := wt.Decision{Source: "document", Routes: []wt.Route{{Name: "vector", Status: wt.Failure}, {Name: "BM25", Status: wt.Success, Hits: 2}}, AfterDedup: 1, Rerank: &wt.Route{Name: "cross", Status: wt.Timeout, Reason: "slow"}, SelectedBy: []string{"BM25"}}
	if err := wt.RecordRAG(ctx, "hybrid", wt.Retrieval{Decision: &d, Candidates: []wt.Candidate{{ID: "doc", Selected: true}}}); err != nil {
		t.Fatal(err)
	}
	if err := wt.RecordRAG(ctx, "hybrid", wt.Retrieval{Decision: &wt.Decision{Source: "bypass", Reason: "design"}}); err != nil {
		t.Fatal(err)
	}
	if err := wt.RecordRAG(ctx, "hybrid", wt.Retrieval{Decision: &wt.Decision{Source: "fallback", Reason: "empty", Routes: []wt.Route{{Name: "BM25", Status: wt.Success}}}}); err != nil {
		t.Fatal(err)
	}
	if wt.RecordRAG(ctx, "invalid", wt.Retrieval{Decision: &d}) == nil {
		t.Fatal("missing chosen document")
	}
	for k, w := range map[string]wt.Wait{
		"visible": {ModelStart: wt.Millis(10), FirstToken: wt.Millis(60), FirstPush: wt.Millis(75), Visible: wt.Millis(115), Thinking: wt.Millis(30000)},
		"pushed":  {FirstPush: wt.Millis(50)},
		"timeout": {}, "disconnected": {}, "quit": {},
	} {
		if err := wt.RecordWait(ctx, k, w); err != nil {
			t.Fatal(err)
		}
	}
	if wt.RecordWait(ctx, "visible", wt.Wait{}) == nil || wt.RecordWait(ctx, "pushed", wt.Wait{FirstPush: wt.Millis(1), FirstToken: wt.Millis(2), ModelStart: wt.Millis(0)}) == nil {
		t.Fatal("accepted inconsistent waits")
	}
	done(nil)
	stop()
	now := time.Now().UnixMilli() + 1
	scope := fmt.Sprintf("&project=InterviewAgent&from=%d&to=%d&session=session", now-60000, now)
	for kind, n := range map[string]int{"rag": 3, "wait": 5} {
		var result output
		raw := apiCall(t, "GET", "analysis?kind="+kind+scope, "", 200)
		if json.Unmarshal([]byte(raw), &result) != nil || len(result.Rows) != n {
			t.Fatal(raw)
		}
		if kind == "rag" && strings.Count(raw, "DEGRADED") != 2 {
			t.Fatal(raw)
		}
		if kind == "wait" && (!strings.Contains(raw, "CANCELLED") || !strings.Contains(raw, "115")) {
			t.Fatal(raw)
		}
	}
	v, err := repo.AlarmValue(model.Alarm{Project: "InterviewAgent", Service: "rag", Signal: "zero", Minutes: 1}, now)
	if err != nil || !v.Valid || v.Float64 != 1 {
		t.Fatal(v, err)
	}
}

func TestTaskLifecycle(t *testing.T) {
	isolatedStore(t)
	stop := simulatedSDK(t, "ZTimer", "ztimer")
	ctx := context.Background()
	record := func(id, stage, attempt string, at int64, ms int, status wt.Outcome) {
		t.Helper()
		if err := wt.RecordTask(ctx, id, stage, wt.TaskPoint{Scheduled: 2000, Occurred: at, Attempt: attempt, GraceMillis: 100}, time.Duration(ms)*time.Millisecond, status); err != nil {
			t.Fatal(err)
		}
	}
	ok := wt.Outcome{}
	for _, task := range []string{"task", "miss", "dup", "skip", "partial"} {
		record(task, "planned", "", 1000, 0, ok)
	}
	record("task", "finished", "a", 3000, 0, wt.Outcome{Business: wt.Failure})
	record("task", "started", "a", 2030, 0, ok)
	record("task", "queued", "a", 2005, 0, ok)
	record("task", "callback", "a", 2150, 120, wt.Outcome{Err: wt.Code("503"), HTTPStatus: 503})
	record("task", "writeback", "a", 2157, 7, ok)
	record("task", "started", "a", 2030, 0, ok)
	record("dup", "started", "a", 2010, 0, ok)
	record("dup", "started", "b", 2020, 0, ok)
	record("skip", "skipped", "", 2010, 0, wt.Outcome{Status: wt.Skipped})
	record("partial", "callback", "a", 2010, 0, ok)
	record("noplan", "scanned", "", 2010, 0, ok)
	if wt.RecordTask(ctx, "x", "started", wt.TaskPoint{Scheduled: 2000}, 0, ok) == nil {
		t.Fatal("missing attempt")
	}
	stop()
	path := "analysis?project=ZTimer&from=2000&to=2001&kind=task"
	var res struct{ Rows []model.TaskRun }
	raw := apiCall(t, "GET", path, "", 200)
	if json.Unmarshal([]byte(raw), &res) != nil || len(res.Rows) != 6 {
		t.Fatal(raw)
	}
	for _, r := range res.Rows {
		if r.State != map[string]string{"task": "failed", "miss": "missing", "dup": "duplicate", "skip": "skipped", "partial": "incomplete", "noplan": "unknown"}[r.Task] {
			t.Fatal(r)
		}
		if r.Task == "task" && (r.Starts != 1 || *r.Delay != 30 || *r.Queue != 25 || *r.Callback != 120 || *r.Writeback != 7 || r.Business != wt.Failure) {
			t.Fatal(r)
		}
	}
	raw = apiCall(t, "GET", path+"&task=dup", "", 200)
	if json.Unmarshal([]byte(raw), &res) != nil || len(res.Rows) != 1 || res.Rows[0].Starts != 2 {
		t.Fatal(raw)
	}
}

func TestSilenceWindow(t *testing.T) {
	isolatedStore(t)
	for _, signal := range []string{"heartbeat", "noData"} {
		apiCall(t, "POST", "alerts?project=ZTimer", fmt.Sprintf(`{"Service":"xtimer","Signal":"%s","Minutes":1,"Keyword":"scan"}`, signal), 204)
	}
	now := time.Now().UnixMilli()
	check := func(at int64, n int) {
		t.Helper()
		if err := svc.Evaluate(at); err != nil {
			t.Fatal(err)
		}
		var count int
		if err := db.QueryRow("SELECT COUNT(*) FROM alarm_history").Scan(&count); err != nil || count != n {
			t.Fatal(count, err)
		}
	}
	check(now+2000, 0)
	check(now+60001, 2)
	check(now+60002, 2)
	e := wt.Event{Project: "ZTimer", Service: "ztimer", Kind: "heartbeat", Name: "sdk", At: now + 60002}
	send(t, []wt.Event{e}, "unrelated", 204)
	check(now+60003, 2)
	e.Name = "scan"
	send(t, []wt.Event{e}, "beat", 204)
	check(now+60004, 3)
	e.Kind = "metric"
	send(t, []wt.Event{e}, "point", 204)
	check(now+60005, 4)
	check(now+120003, 6)
}
