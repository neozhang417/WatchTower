package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/infrastructure"

	"github.com/go-sql-driver/mysql"
	wt "watchtower.local/sdk/log"
)

// Only the disposable container from scripts/test-standalone.sh has these
// random credentials. Never fall back to the normal Watchtower database.
func isolatedStore(t *testing.T) {
	t.Helper()
	addr, pass := os.Getenv("WT_TEST_ADDR"), os.Getenv("WT_TEST_PASS")
	if addr == "" || pass == "" {
		t.Skip("use scripts/test-standalone.sh")
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host != "127.0.0.1" || port == "3318" {
		t.Fatal("expected a disposable local database")
	}
	cfg := mysql.NewConfig()
	cfg.User = "wt_test"
	cfg.DBName = "watchtower_test"
	cfg.Passwd = pass
	cfg.Net = "tcp"
	cfg.Addr = addr
	cfg.Timeout = 3 * time.Second
	db, err = infrastructure.Connect(cfg, 16)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	orm, err = infrastructure.ORM(db)
	if err != nil {
		t.Fatal(err)
	}
	configure(config.Defaults())
	t.Cleanup(func() { repo.Close() })
	for _, table := range []string{"incident_refs", "events", "batches", "rules", "alarm_rules", "alarm_history"} {
		if _, err := db.Exec("TRUNCATE TABLE watchtower_test." + table); err != nil {
			t.Fatal(err)
		}
	}
}
func event(at int64, msg string) wt.Event {
	return wt.Event{Project: "InterviewAgent", Service: "rag", Kind: "log", Level: "INFO", At: at, Message: msg, Fields: wt.Fields{Trace: "standalone", User: "probe", Function: "BM25.Retrieve"}}
}
func post(h http.Handler, body []byte, key string) int {
	req := httptest.NewRequest("POST", "http://localhost:8788/api/ingest", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Batch", key)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	return w.Code
}
func send(t *testing.T, es []wt.Event, key string, want int) {
	t.Helper()
	body, err := json.Marshal(es)
	if err != nil {
		t.Fatal(err)
	}
	if got := post(routes(), body, key); got != want {
		t.Fatalf("ingest got %d want %d", got, want)
	}
}

type output struct {
	Summary logSummary
	Ceiling string
	Total   Stats
	Rows    []Row
	Latest  int64
}

func logs(t *testing.T, lo, hi int64, query string) output {
	t.Helper()
	path := fmt.Sprintf("http://localhost:8788/api/query?project=InterviewAgent&kind=log&from=%d&to=%d&%s", lo, hi, query)
	w := httptest.NewRecorder()
	routes().ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var d output
	if err := json.NewDecoder(w.Body).Decode(&d); err != nil {
		t.Fatal(err)
	}
	return d
}
func TestLogQuery(t *testing.T) {
	isolatedStore(t)
	a := event(1000, "BM25 中文 Hit")
	b := event(1500, "Milvus timeout")
	b.Function = "Milvus.RetrieveByUser"
	b.Level = "ERROR"
	b.Code = "TIMEOUT"
	c := event(2000, "excluded")
	send(t, []wt.Event{a, b, c}, "window", 204)
	send(t, []wt.Event{a, b, c}, "window", 204)
	d := logs(t, 1000, 2000, "")
	if d.Total.Count != 2 || len(d.Rows) != 2 || d.Rows[0].At != 1500 || d.Latest != 2000 {
		t.Fatalf("bad bounds/dedupe %+v", d)
	}
	if logs(t, 1000, 2000, "level=ERROR").Latest != 1500 {
		t.Fatal("jump to latest did not honor the level filter")
	}
	for q, want := range map[string]int{"q=" + url.QueryEscape("中文 hit"): 1, "level=ERROR&code=TIMEOUT&func=Milvus.RetrieveByUser&user=probe&trace=standalone": 1, "exclude=TIMEOUT,CANCEL": 1, "func=BM25.Retrieve&level=ERROR": 0, "service=other": 0, "q=%25": 0} {
		if n := logs(t, 1000, 2000, q).Total.Count; n != want {
			t.Errorf("%s: %d", q, n)
		}
	}
	for _, bad := range []struct{ project, service, kind string }{{"ZTimer", "gateway", "log"}, {"InterviewAgent", "unknown", "log"}, {"InterviewAgent", "rag", "unknown"}} {
		invalid := a
		invalid.Project = bad.project
		invalid.Service = bad.service
		invalid.Kind = bad.kind
		send(t, []wt.Event{a, invalid}, "invalid", 400)
	}
	if logs(t, 1000, 2000, "").Total.Count != 2 {
		t.Fatal("partial write")
	}
}
func TestPagination(t *testing.T) {
	isolatedStore(t)
	var batch []wt.Event
	for i := 0; i < 165; i++ {
		batch = append(batch, event(1234, fmt.Sprint(i)))
	}
	send(t, batch, "pages", 204)
	seen := map[int64]bool{}
	for page, want := range []int{80, 80, 5, 0} {
		d := logs(t, 1234, 1235, fmt.Sprintf("page=%d", page))
		if d.Total.Count != 165 || len(d.Rows) != want {
			t.Fatal("page count", page)
		}
		for _, e := range d.Rows {
			if seen[e.ID] {
				t.Fatal("duplicate", e.ID)
			}
			seen[e.ID] = true
		}
	}
}
func TestRetryAfterCommit(t *testing.T) {
	isolatedStore(t)
	var requests atomic.Int32
	var first atomic.Value
	handler := routes()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get("X-Batch")
		if requests.Add(1) == 1 {
			first.Store(token)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, r)
			if rec.Code != 204 {
				t.Errorf("commit failed %d", rec.Code)
			}
			w.WriteHeader(503)
			return
		}
		if token == "" || first.Load() != token {
			t.Error("changed batch ID")
		}
		handler.ServeHTTP(w, r)
	}))
	defer s.Close()
	c := wt.New(wt.Config{Endpoint: s.URL, Project: "InterviewAgent", Service: "rag", Level: "DEBUG"})
	l := c.FromContext(wt.With(context.Background(), wt.Fields{Trace: "retry", Function: "BM25.Retrieve", User: "test"}))
	l.Debugf("命中 %d 条", 6)
	c.Close()
	d := logs(t, time.Now().Add(-time.Minute).UnixMilli(), time.Now().UnixMilli()+1, "trace=retry")
	if c.Dropped() != 0 || requests.Load() != 2 || d.Total.Count != 1 || d.Rows[0].Message != "命中 6 条" {
		t.Fatalf("retry failed: %+v", d)
	}
}
func TestInvalidInput(t *testing.T) {
	isolatedStore(t)
	good := event(1000, "first")
	body, _ := json.Marshal([]wt.Event{good})
	for _, bad := range [][]byte{nil, []byte("[]"), append(body, '{'), append(body, body...)} {
		if code := post(routes(), bad, "junk"); code != 400 {
			t.Errorf("invalid JSON accepted, status %d", code)
		}
	}
	if code := post(routes(), body, strings.Repeat("a", 129)); code != 400 {
		t.Errorf("oversized key status %d", code)
	}
	late := good
	late.At = 9223372036854775807
	send(t, []wt.Event{late}, "late", 400)
	if d := logs(t, 999, 1001, ""); d.Total.Count != 0 {
		t.Errorf("invalid batch persisted: %d", d.Total.Count)
	}
}
func TestQueryBounds(t *testing.T) {
	for _, params := range []string{"from=bad&to=1", "from=10&to=10", "from=100&to=10", "from=0&to=31622400001", "from=9223372036854775800&to=9223372036854775807"} {
		w := httptest.NewRecorder()
		routes().ServeHTTP(w, httptest.NewRequest("GET", "http://localhost:8788/api/query?project=InterviewAgent&kind=log&"+params, nil))
		if w.Code != 400 {
			t.Errorf("%s: %d", params, w.Code)
		}
	}
}

func TestSensitiveFields(t *testing.T) {
	isolatedStore(t)
	e := event(1000, "Authorization: Bearer hidden-value")
	e.User = "token=hidden-value"
	e.Resource = "password=hidden-value"
	send(t, []wt.Event{e}, "privacy", 204)
	d := logs(t, 1, 2000, "")
	if d.Total.Count != 1 {
		t.Fatal("missing record")
	}
	b, _ := json.Marshal(d)
	if bytes.Contains(b, []byte("hidden-value")) {
		t.Fatal("sensitive value exposed")
	}
}
func TestBrowser(t *testing.T) {
	isolatedStore(t)
	if err := os.Chdir("../.."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir("server/tests")
	h := routes()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/test-only/ready" {
			io.WriteString(w, "watchtower-test")
			return
		}
		h.ServeHTTP(w, r)
	}))
	defer s.Close()
	node := "node"
	if _, err := exec.LookPath("node.exe"); err == nil {
		node = "node.exe"
	}
	cmd := exec.Command(node, "web/check.cjs", s.URL)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
}

func TestLogSummaryAndLateArrival(t *testing.T) {
	isolatedStore(t)
	batch := make([]wt.Event, 81)
	for i := range batch {
		batch[i] = event(1000, fmt.Sprint(i))
	}
	batch[0].Level = "WARN"
	batch[1].Function = "unknown"
	batch[80].At = 21000
	batch[80].Level = "ERROR"
	batch[80].Function = "RRF.Retrieve"
	send(t, batch, "initial", 204)
	d := logs(t, 1000, 31000, "")
	s := d.Summary
	if len(s.Timeline) != 3 || s.Timeline[0].Warnings != 1 || s.Timeline[1].Count != 0 || s.Timeline[2].Errors != 1 || s.Methods["BM25.Retrieve"] != 79 || s.Methods[""] != 1 || s.Levels["INFO"] != 79 || s.Count != 81 {
		t.Fatal(s)
	}
	send(t, []wt.Event{event(15000, "late")}, "late", 204)
	second := logs(t, 1000, 31000, "page=1&ceiling="+d.Ceiling)
	if second.Total.Count != 81 || len(second.Rows) != 1 || second.Rows[0].Message != "0" {
		t.Fatal(second)
	}
	asc := logs(t, 1000, 31000, "order=asc&trace=standalone")
	if asc.Total.Count != 82 || asc.Rows[0].Message != "0" || asc.Rows[79].Message != "79" {
		t.Fatal(asc)
	}
	filtered := logs(t, 1000, 31000, "level=ERROR")
	if filtered.Summary.Count != 1 || filtered.Summary.Methods["RRF.Retrieve"] != 1 {
		t.Fatal(filtered)
	}
}

func TestLocalRequestTrace(t *testing.T) {
	isolatedStore(t)
	srv := httptest.NewServer(routes())
	defer srv.Close()
	t.Setenv("WATCHTOWER_LOGS_ONLY", "1")
	t.Setenv("WATCHTOWER_URL", srv.URL)
	t.Setenv("WATCHTOWER_LEVEL", "INFO")
	t.Setenv("WATCHTOWER_LOCAL_LEVEL", "OFF")
	closeSDK := wt.Init("InterviewAgent", "rag")
	handler := wt.HTTP(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, done := wt.Start(r.Context(), "function", "BM25.Retrieve")
		wt.FromContext(ctx).Infof("local fixture")
		wt.Metric(ctx, "hits", 2)
		done(wt.Code("TIMEOUT"))
	}))
	req := httptest.NewRequest("GET", "/local-test", nil)
	trace := strings.Repeat("a", 24)
	parent := strings.Repeat("b", 24)
	req.Header.Set("X-Watchtower-Trace", trace)
	req.Header.Set("X-Watchtower-Parent", parent)
	handler.ServeHTTP(httptest.NewRecorder(), req)
	closeSDK()
	now := time.Now().UnixMilli()
	d := logs(t, now-60000, now+1, "trace="+trace)
	if len(d.Rows) != 3 {
		t.Fatal(d)
	}
	var root, child, entry Row
	for _, e := range d.Rows {
		switch {
		case e.Parent == parent:
			root = e
		case e.Code == "TIMEOUT":
			child = e
		case e.Message == "local fixture":
			entry = e
		}
	}
	if root.Span == "" || child.Parent != root.Span || entry.Span == "" || entry.Span != child.Span || child.Level != "ERROR" {
		t.Fatal(d)
	}
}
