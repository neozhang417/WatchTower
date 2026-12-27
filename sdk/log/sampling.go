package log

import (
	"context"
	"hash/fnv"
	"os"
	"strconv"
	"sync"
	"time"
)

// Sampling applies to logs within a local root span, never to measurements.
type Sampling struct {
	Percent int
	Slow    time.Duration
}

func envSampling() *Sampling {
	n, err := strconv.Atoi(os.Getenv("WATCHTOWER_SAMPLE_PERCENT"))
	if err != nil || n < 0 || n > 100 {
		return nil
	}
	slow, _ := time.ParseDuration(os.Getenv("WATCHTOWER_SLOW"))
	if slow <= 0 {
		slow = 3 * time.Second
	}
	return &Sampling{n, slow}
}

// Capture accounts for the local scope up to its root's completion.
// Expected includes the root event, and excludes deliberately filtered
// messages, the duplicate root completion log, and known buffer drops.
type Capture struct {
	Expected, Input, Step, Output, Log, Invalid int
}

func (r Capture) valid() bool {
	for _, n := range []int{r.Expected, r.Input, r.Step, r.Output, r.Log, r.Invalid} {
		if n < 0 || n > 1e9 {
			return false
		}
	}
	return r.Expected > 0
}
func (b *tailBuffer) active() bool {
	if b == nil {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return !b.done
}
func (b *tailBuffer) invalid() {
	if b != nil {
		b.mu.Lock()
		b.report.Invalid++
		b.mu.Unlock()
	}
}

type tailBuffer struct {
	root        string
	debugOnly   bool
	exceptional bool
	report      Capture
	mu          sync.Mutex
	events      []Event
	bytes       int64
	keep, done  bool
}

func newTail(trace string, p int) *tailBuffer {
	h := fnv.New32a()
	h.Write([]byte(trace))
	return &tailBuffer{keep: int(h.Sum32()%100) < p}
}
func (b *tailBuffer) retain() {
	if b != nil {
		b.mu.Lock()
		b.keep = true
		b.mu.Unlock()
	}
}

// Retain keeps the current local trace, for example after an unexpected result.
func Retain(ctx context.Context) { Get(ctx).tail.retain() }
func (c *Client) capture(e *Event) bool {
	b := e.tail
	if b == nil {
		return false
	}
	e.tail = nil
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done {
		return e.Level == "DEBUG" && c.remoteRank > 0 && !c.matches(e.Fields)
	}
	if e.Failed || e.Level == "ERROR" || e.Extra.Business == Failure || e.Extra.Status == Degraded {
		b.exceptional = true
	}
	matched := c.matches(e.Fields)
	if e.noteworthy() || e.Failed || e.Level == "ERROR" || e.Extra.Timeout || e.Code == "TIMEOUT" || matched {
		b.keep = true
	}
	if !(e.Span == b.root && e.Extra.Completion) {
		e.Extra.Scope = b.root
		b.report.Expected++
		if e.Span == b.root && e.Extra.Started > 0 && b.keep {
			snapshot := b.report
			e.Extra.Capture = &snapshot
		}
	}
	// A retained root's completion carries the manifest in logs-only mode.
	// It must survive even when every tail slot already holds a snapshot.
	if e.Span == b.root && b.keep && (e.Extra.Capture != nil || e.Extra.Completion) {
		return false
	}
	if e.Kind != "log" || e.Level == "ERROR" || b.debugOnly && (e.Level != "DEBUG" || c.remoteRank == 0 || matched) {
		return false
	}
	e.Extra.IncidentOnly = b.debugOnly
	n := size(e)
	full := len(b.events) >= 256 || b.bytes+n > 512<<10
	if !full && c.buffered.Add(n) > 16<<20 {
		c.buffered.Add(-n)
		full = true
	}
	if full {
		if e.Extra.Scope != "" {
			b.report.Expected--
		}
		switch e.Extra.Phase {
		case "input":
			b.report.Input++
		case "step":
			b.report.Step++
		case "output":
			b.report.Output++
		default:
			b.report.Log++
		}
		c.dropped.Add(1)
		return true
	}
	b.bytes += n
	b.events = append(b.events, *e)
	return true
}
func (c *Client) finishTail(b *tailBuffer, elapsed time.Duration) {
	b.mu.Lock()
	if b.done {
		b.mu.Unlock()
		return
	}
	b.done = true
	keep := b.keep || (c.cfg.Sampling != nil && c.cfg.Sampling.Slow > 0 && elapsed >= c.cfg.Sampling.Slow)
	events := b.events
	exceptional := b.exceptional
	b.events = nil
	c.buffered.Add(-b.bytes)
	b.mu.Unlock()
	if keep {
		for _, e := range events {
			if !exceptional {
				e.Extra.IncidentOnly = false
			}
			c.publish(e)
		}
	} else {
		c.sampled.Add(uint64(len(events)))
	}
}
func (c *Client) SampledOut() uint64 { return c.sampled.Load() }
