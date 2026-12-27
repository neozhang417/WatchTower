package log

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"runtime"
	"strconv"
)

// Transport wraps an HTTP transport without changing the caller's request.
type Transport struct{ Base http.RoundTripper }

func (t Transport) RoundTrip(r *http.Request) (*http.Response, error) {
	next := t.Base
	if next == nil {
		next = http.DefaultTransport
	}
	f := Get(r.Context())
	f.Resource = r.URL.Host
	ctx, end := StartOutcome(With(r.Context(), f), "out", r.Method+" "+r.URL.Host)
	req := r.Clone(ctx)
	fields := Get(ctx)
	if req.Header == nil {
		req.Header = make(http.Header)
	}
	req.Header.Set("X-Watchtower-Trace", fields.Trace)
	req.Header.Set("X-Watchtower-Parent", fields.Span)
	res, err := next.RoundTrip(req)
	if err != nil {
		end(Outcome{Err: err})
	} else {
		o := Outcome{HTTPStatus: res.StatusCode}
		if res.StatusCode >= 400 {
			o.Err = Code(strconv.Itoa(res.StatusCode))
		}
		end(o)
	}
	return res, err
}

// Observe wraps a downstream operation without recording arguments or SQL text.
func Observe[T any](ctx context.Context, resource, operation string, fn func(context.Context) (T, error)) (v T, err error) {
	f := Get(ctx)
	f.Resource = resource
	ctx, done := Start(With(ctx, f), "out", operation)
	defer func() {
		if p := recover(); p != nil {
			done(Code("panic"))
			panic(p)
		}
		done(err)
	}()
	return fn(ctx)
}

type Candidate struct {
	ID                  string
	BM25, Vector, Fused int
	Score               float64
	Selected            bool
}
type Retrieval struct {
	Decision   *Decision `json:",omitempty"`
	Candidates []Candidate
	Millis     float64
}
type Usage struct {
	Model                                 string
	Input, Output, ContextLimit           int
	TTFT, Millis, InputPrice, OutputPrice float64 // milliseconds and CNY per million tokens
}

func Session(ctx context.Context, id string, round int) context.Context {
	f := Get(ctx)
	f.Extra.Session = id
	f.Extra.Round = round
	return With(ctx, f)
}
func RecordRAG(ctx context.Context, method string, r Retrieval) error {
	if r.Candidates == nil {
		r.Candidates = []Candidate{}
	}
	if len(r.Candidates) == 0 && (r.Decision == nil || r.Decision.Source != "bypass") {
		Retain(ctx)
	}
	return recordAnalysis(ctx, "rag", method, r.Millis, r)
}
func RecordLLM(ctx context.Context, u Usage) error {
	return recordAnalysis(ctx, "llm", u.Model, u.Millis, u)
}
func recordAnalysis(ctx context.Context, kind, name string, ms float64, v any) error {
	return publishAnalysis(ctx, Event{Fields: Get(ctx), Kind: kind, Name: name, Value: ms}, v)
}
func publishAnalysis(ctx context.Context, e Event, v any) (result error) {
	c := clientFor(ctx)
	defer func() {
		if result != nil {
			e.tail.invalid()
		}
	}()
	if c == nil {
		return errors.New("watchtower: SDK not initialized")
	}
	raw, err := json.Marshal(v)
	if err != nil || len(raw) > maxPayload {
		return ErrPayload
	}
	clean, err := CleanPayload(raw)
	if err != nil {
		return err
	}
	e.Extra.Payload = clean
	e.PrepareAnalysis()
	if !e.ValidAnalysis() || !e.ValidFields() {
		return ErrPayload
	}
	c.enqueueClean(e)
	return nil
}
func (e Event) ValidAnalysis() bool {
	if e.Kind != "llm" && e.Kind != "rag" && e.Kind != "task" && e.Kind != "wait" {
		return true
	}
	if e.Name == "" || e.Value < 0 || math.IsInf(e.Value, 0) || math.IsNaN(e.Value) {
		return false
	}
	if e.Kind == "task" {
		return e.validTask()
	}
	if e.Kind == "wait" {
		return e.validWait()
	}
	if e.Kind == "llm" {
		var u Usage
		return json.Unmarshal(e.Extra.Payload, &u) == nil && u.Model != "" && u.Model == e.Name && u.Input >= 0 && u.Output >= 0 && u.Input <= 1e9 && u.Output <= 1e9 && u.InputPrice >= 0 && u.OutputPrice >= 0 && u.InputPrice <= 1e9 && u.OutputPrice <= 1e9 && u.TTFT >= 0 && u.Millis >= u.TTFT && u.ContextLimit >= 0 && u.Millis == e.Value
	}
	var r Retrieval
	if json.Unmarshal(e.Extra.Payload, &r) != nil || r.Millis != e.Value {
		return false
	}
	if r.Decision != nil && !r.Decision.valid(r.Candidates) {
		return false
	}
	for _, d := range r.Candidates {
		if d.ID == "" || d.BM25 < 0 || d.Vector < 0 || d.Fused < 0 {
			return false
		}
	}
	return true
}

// Runtime returns a point-in-time Go process and optional connection pool sample.
func Runtime(db *sql.DB) map[string]float64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	threads, _ := runtime.ThreadCreateProfile(nil)
	out := map[string]float64{"Goroutines": float64(runtime.NumGoroutine()), "Heap Alloc MiB": float64(m.HeapAlloc) / (1 << 20), "Heap Inuse MiB": float64(m.HeapInuse) / (1 << 20), "GC count": float64(m.NumGC), "GC last ms": 0, "Threads": float64(threads)}
	if m.NumGC > 0 {
		out["GC last ms"] = float64(m.PauseNs[(m.NumGC-1)%256]) / 1e6
	}
	if db != nil {
		s := db.Stats()
		out["DB open"] = float64(s.OpenConnections)
		out["DB in use"] = float64(s.InUse)
		out["DB wait count"] = float64(s.WaitCount)
	}
	return out
}
func (c *Client) ReportRuntime(instance string, db *sql.DB) {
	metrics := Runtime(db)
	metrics["SDK dropped"] = float64(c.Dropped())
	metrics["SDK pending"] = float64(c.Pending())
	metrics["SDK sampled out"] = float64(c.SampledOut())
	head := c.normal.head.Load()
	metrics["SDK queue"] = float64(c.normal.tail.Load()-head) + float64(len(c.critical))
	ok, failed := c.replayOK.Load(), c.replayFailed.Load()
	if ok+failed > 0 {
		metrics["Replay success %"] = 100 * float64(ok) / float64(ok+failed)
	}
	metrics["SDK buffered KiB"] = float64(c.buffered.Load()) / 1024
	for name, v := range metrics {
		c.enqueue(Event{Kind: "resource", Fields: Fields{Resource: instance}, Name: name, Value: v})
	}
}

// SQL instruments database/sql context operations without logging query text or parameters.
type SQL struct {
	*sql.DB
	Resource string
}

func (s SQL) ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return Observe(ctx, s.Resource, "sql.Exec", func(c context.Context) (sql.Result, error) { return s.DB.ExecContext(c, query, args...) })
}
func (s SQL) QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return Observe(ctx, s.Resource, "sql.Query", func(c context.Context) (*sql.Rows, error) { return s.DB.QueryContext(c, query, args...) })
}

// ReportRuntime samples the SDK created by Init.
func ReportRuntime(instance string, db *sql.DB) {
	if c := global.Load(); c != nil {
		c.ReportRuntime(instance, db)
	}
}
