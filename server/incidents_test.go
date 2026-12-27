package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	wt "watchtower.local/sdk/log"
)

func TestGrouping(t *testing.T) {
	a := event(1, "lookup user_id=alice-303 traceId=492abe timeout after 1.03s")
	b := a
	b.Message = "lookup user_id=bob-9 traceId=789afe timeout after 2.15s"
	if describe(a) != describe(b) {
		t.Fatal(describe(a), describe(b))
	}
	b.Code = "503"
	if describe(a) == describe(b) {
		t.Fatal("mixed error codes")
	}
	b = a
	b.Extra.Site = "other.go:9"
	if describe(a) == describe(b) {
		t.Fatal("mixed call sites")
	}
}
func TestIncidentSDK(t *testing.T) {
	isolatedStore(t)
	t.Setenv("WATCHTOWER_SAMPLE_PERCENT", "")
	t.Setenv("WATCHTOWER_INCIDENTS", "")
	t.Setenv("WATCHTOWER_LEVEL", "INFO")
	stop := simulatedSDK(t, "InterviewAgent", "rag")
	var trace string
	for i := 0; i < 4; i++ {
		ctx := wt.With(context.Background(), wt.Fields{User: fmt.Sprint(i % 2)})
		ctx, end := wt.Start(ctx, "agent", "plan")
		logger := wt.FromContext(ctx)
		if err := logger.Input(map[string]any{"query": "private query", "password": "private password", "safe": 3}); err != nil {
			t.Fatal(err)
		}
		logger.Infof("progress")
		if i == 0 {
			end(nil)
			continue
		}
		trace = wt.Get(ctx).Trace
		logger.Errorf("lookup job %d timeout", i)
		end(errors.New("timeout"))
	}
	stop()
	now := time.Now().UnixMilli() + 1
	path := fmt.Sprintf("incidents?project=InterviewAgent&service=rag&from=%d&to=%d", now-60000, now)
	raw := apiCall(t, "GET", path, "", 200)
	var result struct{ Rows []incident }
	if json.Unmarshal([]byte(raw), &result) != nil || len(result.Rows) != 2 {
		t.Fatal(raw)
	}
	for _, g := range result.Rows {
		var n int
		for _, x := range g.Trend {
			n += x
		}
		if n != 3 || g.Count != 3 || g.Users != 2 || len(g.Examples) != 3 || g.First > g.Last {
			t.Fatal(raw)
		}
		if g.Kind == "log" && !strings.HasPrefix(g.Site, "incidents_test.go:") {
			t.Fatal(g.Site)
		}
	}
	var inputs int
	if err := db.QueryRow("SELECT COUNT(*) FROM events WHERE JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Phase'))='input'").Scan(&inputs); err != nil || inputs != 3 {
		t.Fatal(inputs, err)
	}
	path = "scene?project=InterviewAgent&trace=" + trace
	raw = apiCall(t, "GET", path+"&download=1", "", 200)
	var scene struct {
		Report sceneReport
		Rows   []Row
	}
	if json.Unmarshal([]byte(raw), &scene) != nil || len(scene.Rows) != 5 || scene.Report.Scopes != 1 || scene.Report.Missing != 0 || scene.Report.Unverified != 0 || strings.Contains(raw, "private") || !strings.Contains(raw, "safe") {
		t.Fatal(raw)
	}
	apiCall(t, "GET", "scene?project=ZTimer&trace="+trace, "", 404)
	apiCall(t, "GET", "scene?project=ZTimer&trace=", "", 400)
}
func TestIncidentCapacity(t *testing.T) {
	isolatedStore(t)
	t.Setenv("WATCHTOWER_SAMPLE_PERCENT", "")
	t.Setenv("WATCHTOWER_LEVEL", "INFO")
	t.Setenv("WATCHTOWER_INCIDENTS", "")
	stop := simulatedSDK(t, "ZTimer", "ztimer")
	ctx, end := wt.Start(context.Background(), "in", "worker")
	l := wt.FromContext(ctx)
	for i := 0; i < 260; i++ {
		_ = l.Step("progress", i)
	}
	_ = l.Output(make(chan int))
	end(wt.Code("TIMEOUT"))
	stop()
	raw := apiCall(t, "GET", "scene?project=ZTimer&trace="+wt.Get(ctx).Trace, "", 200)
	var scene struct{ Report sceneReport }
	if json.Unmarshal([]byte(raw), &scene) != nil || scene.Report.Lost.Step != 4 || scene.Report.Lost.Invalid != 1 || scene.Report.Missing != 0 || scene.Report.Events != 258 {
		t.Fatal(scene.Report)
	}
}
func TestIncidentRetention(t *testing.T) {
	isolatedStore(t)
	now := time.Now().UnixMilli()
	oldCount, oldDays := sampleCount, sampleDays
	defer func() { sampleCount, sampleDays = oldCount, oldDays }()
	sampleCount, sampleDays = 2, 45
	e := event(now-31*dayMs, "job 1 failed")
	e.Level = "ERROR"
	events := []wt.Event{}
	for i := 0; i < 3; i++ {
		e.Trace = fmt.Sprint("old-", i)
		e.At++
		events = append(events, e)
	}
	send(t, events, "errors", 204)
	send(t, events, "errors", 204)
	e.At -= 1000
	e.Level = "DEBUG"
	e.Message = "late arrived"
	send(t, []wt.Event{e}, "late", 204)
	if err := expireEvents(now); err != nil {
		t.Fatal(err)
	}
	if n := logs(t, now-32*dayMs, now, "").Total.Count; n != 3 {
		t.Fatal(n)
	}
	apiCall(t, "GET", "scene?project=InterviewAgent&trace=old-0", "", 404)
	if !strings.Contains(apiCall(t, "GET", "scene?project=InterviewAgent&trace=old-2", "", 200), "late arrived") {
		t.Fatal("lost context")
	}
	if err := expireEvents(now + 16*dayMs); err != nil {
		t.Fatal(err)
	}
	apiCall(t, "GET", "scene?project=InterviewAgent&trace=old-2", "", 404)
}
func TestSceneExportWholeTrace(t *testing.T) {
	isolatedStore(t)
	batch := make([]wt.Event, 350)
	for i := range batch {
		e := event(1000+int64(i), "probe@example.test")
		e.Extra.Payload = json.RawMessage(`{"nested":{"phone":"private","token":"private","id":9007199254740993}}`)
		e.Parent = "missing"
		e.Span = "child"
		batch[i] = e
	}
	for range 3 {
		send(t, batch, "", 204)
	}
	path := "scene?project=InterviewAgent&trace=standalone"
	var scene struct {
		Report sceneReport
		Rows   []Row
	}
	if json.Unmarshal([]byte(apiCall(t, "GET", path, "", 200)), &scene) != nil || len(scene.Rows) != 1000 || !scene.Report.Truncated {
		t.Fatal(scene.Report)
	}
	raw := apiCall(t, "GET", path+"&download=1", "", 200)
	if json.Unmarshal([]byte(raw), &scene) != nil || len(scene.Rows) != 1050 || scene.Report.Truncated || scene.Report.MissingParents != 1 || strings.Contains(raw, "private") || strings.Contains(raw, "probe") || !strings.Contains(raw, "9007199254740993") {
		t.Fatal(scene.Report)
	}
}

func TestShortIncidentExpiry(t *testing.T) {
	isolatedStore(t)
	now := time.Now().UnixMilli()
	old := sampleDays
	sampleDays = 2
	defer func() { sampleDays = old }()
	e := event(now-3*dayMs, "failed")
	e.Level = "ERROR"
	extra := event(e.At-1, "snapshot")
	extra.Level = "DEBUG"
	extra.Extra.IncidentOnly = true
	regular := event(e.At-2, "ordinary debug")
	regular.Level = "DEBUG"
	send(t, []wt.Event{e, extra, regular}, "expiry", 204)
	if err := expireEvents(now); err != nil {
		t.Fatal(err)
	}
	raw := apiCall(t, "GET", "scene?project=InterviewAgent&trace=standalone", "", 200)
	if strings.Contains(raw, "snapshot") || !strings.Contains(raw, "ordinary debug") || !strings.Contains(raw, "failed") {
		t.Fatal(raw)
	}
}

func TestSceneCoverage(t *testing.T) {
	var c coverage
	e := event(1, "start")
	e.Kind = "agent"
	e.Span = "root"
	e.Extra.Scope = e.Span
	e.Extra.Capture = &wt.Capture{Expected: 2}
	c.observe(Row{Event: e})
	if c.result().Missing != 1 {
		t.Fatal(c.result())
	}
	e.Kind = "log"
	e.Extra.Capture = nil
	c.observe(Row{Event: e})
	if c.result().Missing != 0 || c.result().Unverified != 0 {
		t.Fatal(c.result())
	}
}

func TestSamplePriority(t *testing.T) {
	old := sampleCount
	sampleCount = 1
	defer func() { sampleCount = old }()
	g := incident{users: map[string]bool{}}
	for _, tr := range []string{"", "[敏感内容已隐藏]", "usable"} {
		e := event(1000, "same")
		e.Trace = tr
		g.add(e, 1, 2000)
	}
	if len(g.Examples) != 1 || g.Examples[0].Trace != "usable" {
		t.Fatal(g.Examples)
	}
}
func TestScenePrivacy(t *testing.T) {
	if usableTrace(" ") || usableTrace("same ") {
		t.Error("ambiguous ID accepted")
	}
	e := Row{Event: event(1000, "question=private")}
	e.Level = "token=private"
	e.Extra.Payload = json.RawMessage(`{"user-id":"private","system-prompt":"private","session-id":"private"}`)
	scrubRow(&e)
	b, _ := json.Marshal(e)
	if strings.Contains(string(b), "private") {
		t.Error("unredacted personal field")
	}
}

func TestIncidentStorm(t *testing.T) {
	isolatedStore(t)
	srv := httptest.NewServer(routes())
	defer srv.Close()
	const writers = 16
	const each = 64
	c := wt.New(wt.Config{Project: "InterviewAgent", Service: "rag", Endpoint: srv.URL, IncidentDebug: true})
	var wg sync.WaitGroup
	for i := 0; i < writers; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < each; j++ {
				trace := fmt.Sprintf("storm-%d-%d", i, j)
				ctx := wt.With(context.Background(), wt.Fields{Trace: trace, User: fmt.Sprint(i)})
				ctx, end := c.Start(ctx, "agent", "rerank")
				if err := wt.FromContext(ctx).Input(map[string]any{"n": j}); err != nil {
					t.Error(err)
				}
				_, finish := wt.Start(ctx, "out", "search")
				finish(wt.Code("503"))
				end(nil)
			}
		}(i)
	}
	wg.Wait()
	c.Close()
	if c.Dropped() != 0 {
		t.Fatal("unexpected drops", c.Dropped())
	}
	n := writers * each
	var total, complete int
	if err := db.QueryRow(`SELECT COUNT(*),SUM(cnt=5 AND snapshots=1 AND expected=4)
 FROM (SELECT trace,COUNT(*) cnt,SUM(level='DEBUG') snapshots,MAX(CAST(JSON_EXTRACT(extra,'$.Capture.Expected') AS UNSIGNED)) expected FROM events GROUP BY trace) s`).Scan(&total, &complete); err != nil || total != n || complete != n {
		t.Fatal(total, complete, err)
	}
	now := time.Now().UnixMilli() + 1
	path := fmt.Sprintf("incidents?project=InterviewAgent&from=%d&to=%d", now-60000, now)
	raw := apiCall(t, "GET", path, "", 200)
	var list struct{ Rows []incident }
	if json.Unmarshal([]byte(raw), &list) != nil || len(list.Rows) != 1 || list.Rows[0].Count != n || list.Rows[0].Users != writers || len(list.Rows[0].Examples) != sampleCount {
		t.Fatal(raw)
	}
	if err := expireEvents(now); err != nil {
		t.Fatal(err)
	}
	for _, x := range list.Rows[0].Examples {
		var n int
		if err := db.QueryRow("SELECT COUNT(*) FROM incident_refs WHERE trace=?", x.Trace).Scan(&n); err != nil || n != 1 {
			t.Fatal(x.Trace, err)
		}
	}
	t.Logf("%d traces, %d events, %d complete, one error group, %d recent samples", n, n*5, complete, sampleCount)
}

func TestSceneTraceIsolation(t *testing.T) {
	isolatedStore(t)
	e := event(1000, "ok")
	other := e
	other.Project = "ZTimer"
	other.Service = "ztimer"
	other.Message = "foreign"
	send(t, []wt.Event{e, other}, "two-projects", 204)
	other = e
	other.Message = "padding"
	other.Trace += " "
	send(t, []wt.Event{other}, "padded", 400)
	// Legacy rows may contain IDs which compare equal under MySQL PAD SPACE.
	if err := write([]wt.Event{other}, "", nil); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"scene?download=1", "traces?from=1&to=2000"} {
		path += "&project=InterviewAgent&trace="
		apiCall(t, "GET", path+"%20", "", 400)
		apiCall(t, "GET", path+"standalone%20", "", 400)
		raw := apiCall(t, "GET", path+"standalone", "", 200)
		if !strings.Contains(raw, "ok") || strings.Contains(raw, "foreign") || strings.Contains(raw, "padding") {
			t.Fatal(raw)
		}
	}
}

func TestIncidentReplay(t *testing.T) {
	isolatedStore(t)
	a := event(1010, "invalid response")
	a.Level = "ERROR"
	a.Span = "s"
	a.Extra.Scope = "s"
	a.Extra.Capture = &wt.Capture{Expected: 2}
	b := a
	b.At = 1000
	b.Extra.Capture = nil
	b.Level = "DEBUG"
	b.Message = "context"
	for range 2 {
		send(t, []wt.Event{a}, "replay-end", 204)
	}
	path := "scene?project=InterviewAgent&trace=standalone"
	if !strings.Contains(apiCall(t, "GET", path, "", 200), `"Missing":1`) {
		t.Fatal("missing batch not detected")
	}
	for range 2 {
		send(t, []wt.Event{b}, "replay-context", 204)
	}
	raw := apiCall(t, "GET", path+"&download=1", "", 200)
	var res struct {
		Rows   []Row
		Report sceneReport
	}
	if json.Unmarshal([]byte(raw), &res) != nil || len(res.Rows) != 2 || res.Rows[0].At != 1000 || res.Report.Missing != 0 || res.Report.Unverified != 0 {
		t.Fatal(raw)
	}
}
