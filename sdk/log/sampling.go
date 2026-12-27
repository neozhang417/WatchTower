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

type tailBuffer struct {
	mu         sync.Mutex
	events     []Event
	bytes      int64
	keep, done bool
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
func (c *Client) capture(e Event) bool {
	b := e.tail
	if b == nil {
		return false
	}
	e.tail = nil
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done {
		return false
	}
	if e.noteworthy() || e.Failed || e.Level == "ERROR" || e.Extra.Timeout || e.Code == "TIMEOUT" || c.matches(e.Fields) {
		b.keep = true
	}
	if e.Kind != "log" || e.Level == "ERROR" {
		return false
	}
	n := size(&e)
	if len(b.events) >= 256 || b.bytes+n > 512<<10 {
		c.dropped.Add(1)
		return true
	}
	if c.buffered.Add(n) > 16<<20 {
		c.buffered.Add(-n)
		c.dropped.Add(1)
		return true
	}
	b.bytes += n
	b.events = append(b.events, e)
	return true
}
func (c *Client) finishTail(b *tailBuffer, elapsed time.Duration) {
	b.mu.Lock()
	if b.done {
		b.mu.Unlock()
		return
	}
	b.done = true
	keep := b.keep || (c.cfg.Sampling.Slow > 0 && elapsed >= c.cfg.Sampling.Slow)
	events := b.events
	b.events = nil
	c.buffered.Add(-b.bytes)
	b.mu.Unlock()
	if keep {
		for _, e := range events {
			c.publish(e)
		}
	} else {
		c.sampled.Add(uint64(len(events)))
	}
}
func (c *Client) SampledOut() uint64 { return c.sampled.Load() }
