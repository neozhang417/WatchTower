package tests

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
	wt "watchtower.local/sdk/log"
)

func TestDynamicDebugTrace(t *testing.T) {
	isolatedStore(t)
	srv := httptest.NewServer(routes())
	defer srv.Close()
	api := func(method, path, body string, want int) string {
		req, _ := http.NewRequest(method, srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res, err := srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		data, _ := io.ReadAll(res.Body)
		if res.StatusCode != want {
			t.Fatal(res.StatusCode, string(data))
		}
		return string(data)
	}
	const path = "/api/debug?project=InterviewAgent&service=rag"
	api("POST", path, `{"Minutes":5}`, 400)
	api("POST", path, `{"User":"u","Minutes":61}`, 400)
	rules := api("POST", path, `{"User":"u","Agent":"planner","Function":"retrieve","Minutes":5}`, 200)
	var grants []wt.DebugRule
	if json.Unmarshal([]byte(rules), &grants) != nil || len(grants) != 1 {
		t.Fatal(rules)
	}
	c := wt.New(wt.Config{Project: "InterviewAgent", Service: "rag", Endpoint: srv.URL, DynamicDebug: true})
	defer c.Close()
	f := wt.Fields{Trace: "sample", Span: "leaf", Parent: "root", Agent: "planner", User: "u", Function: "retrieve"}
	l := c.FromContext(wt.With(context.Background(), f))
	wait := func(enabled bool) {
		deadline := time.Now().Add(5 * time.Second)
		for l.DebugEnabled() != enabled && time.Now().Before(deadline) {
			time.Sleep(20 * time.Millisecond)
		}
		if l.DebugEnabled() != enabled {
			t.Fatal("rule sync failed")
		}
	}
	wait(true)
	f.User = "someone-else"
	c.FromContext(wt.With(context.Background(), f)).Debugf("unmatched")
	l.Debugf("match")
	if l.Input(map[string]any{"topK": 5}) != nil || l.Step("rank", []any{map[string]any{"id": "needle", "token": "fixture"}}) != nil || l.Output(false) != nil {
		t.Fatal("capture failed")
	}
	api("DELETE", path+"&id="+grants[0].ID, "{}", 200)
	wait(false)
	l.Debugf("revoked")
	c.Close()
	now := time.Now().UnixMilli()
	d := logs(t, now-60000, now+1, "trace=sample&q=needle")
	if len(d.Rows) != 1 || d.Rows[0].Extra.Phase != "step" {
		t.Fatal(d)
	}
	bounds := "from=" + strconv.FormatInt(now-60000, 10) + "&to=" + strconv.FormatInt(now+1, 10)
	list := api("GET", "/api/traces?project=InterviewAgent&user=u&"+bounds, "", 200)
	if !strings.Contains(list, "sample") {
		t.Fatal(list)
	}
	query := "/api/traces?trace=sample&" + bounds + "&project="
	var result struct{ Rows []Row }
	got := api("GET", query+"InterviewAgent", "", 200)
	if json.Unmarshal([]byte(got), &result) != nil || len(result.Rows) != 4 || strings.Contains(got, "fixture") {
		t.Fatal(got)
	}
	if strings.Contains(api("GET", query+"ZTimer", "", 200), "needle") {
		t.Fatal("cross-project trace")
	}
}
