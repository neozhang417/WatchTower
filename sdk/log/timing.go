package log

import (
	"context"
	"encoding/json"
	"time"
)

// TaskPoint identifies an occurrence by task ID plus Scheduled (Unix ms).
// Attempt is stable within one execution and unique across separate starts.
type TaskPoint struct {
	Scheduled, Occurred int64
	Attempt             string
	GraceMillis         int64
}

func RecordTask(ctx context.Context, id, stage string, point TaskPoint, elapsed time.Duration, result Outcome) error {
	if point.Occurred == 0 {
		point.Occurred = time.Now().UnixMilli()
	}
	e := Event{Fields: Get(ctx), Kind: "task", Name: stage, Value: float64(elapsed) / 1e6}
	e.Task = id
	e.complete(result)
	return publishAnalysis(ctx, e, point)
}
func (e Event) validTask() bool {
	var p TaskPoint
	if e.Task == "" || len(e.Task) > 255 || e.Value > 86400000 || json.Unmarshal(e.Extra.Payload, &p) != nil ||
		p.Scheduled <= 0 || p.Scheduled > 253402300799999 || p.Occurred <= 0 || p.Occurred > 253402300799999 ||
		p.GraceMillis < 0 || p.GraceMillis > 86400000 || len(p.Attempt) > 128 {
		return false
	}
	switch e.Name {
	case "planned":
		return p.GraceMillis > 0 && p.Attempt == ""
	case "migrated", "scanned", "skipped":
		return true
	case "queued", "started", "callback", "writeback", "finished":
		return p.Attempt != ""
	}
	return false
}

// Wait uses offsets on a single server clock from receipt. Visible measures
// submit-to-first-paint on the browser's own clock, never a server timestamp.
// A nil duration means this stage wasn't observed.
type Wait struct {
	ModelStart, FirstPush *float64
	FirstToken            *float64 `json:"FirstContent"`
	Visible, Thinking     *float64
}

func Millis(ms float64) *float64 { return &ms }
func RecordWait(ctx context.Context, result string, w Wait) error {
	return recordAnalysis(ctx, "wait", result, 0, w)
}
func (e Event) validWait() bool {
	var w Wait
	if e.Extra.Session == "" || e.Extra.Round < 1 || e.Value != 0 || json.Unmarshal(e.Extra.Payload, &w) != nil || string(e.Extra.Payload) == "null" {
		return false
	}
	for _, ms := range []*float64{w.ModelStart, w.FirstToken, w.FirstPush, w.Visible, w.Thinking} {
		if ms != nil && (*ms < 0 || *ms > 86400000) {
			return false
		}
	}
	if w.FirstToken != nil && (w.ModelStart == nil || *w.FirstToken < *w.ModelStart) || w.FirstPush != nil && w.FirstToken != nil && *w.FirstPush < *w.FirstToken || w.FirstPush != nil && w.ModelStart != nil && *w.FirstPush < *w.ModelStart {
		return false
	}
	if w.Visible != nil {
		return e.Name == "visible"
	}
	switch e.Name {
	case "pushed":
		return w.FirstPush != nil
	case "quit", "disconnected", "timeout", "error":
		return true
	}
	return false
}
