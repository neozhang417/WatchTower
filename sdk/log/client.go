package log

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

type Extra struct {
	IncidentOnly bool              `json:",omitempty"`
	Site         string            `json:",omitempty"`
	ErrorType    string            `json:",omitempty"`
	Completion   bool              `json:",omitempty"`
	Scope        string            `json:",omitempty"`
	Capture      *Capture          `json:",omitempty"`
	Status       string            `json:",omitempty"`
	Business     string            `json:",omitempty"`
	Reason       string            `json:",omitempty"`
	HTTPStatus   int               `json:",omitempty"`
	Session      string            `json:",omitempty"`
	Round        int               `json:",omitempty"`
	Started      int64             `json:",omitempty"`
	Payload      json.RawMessage   `json:",omitempty"`
	Phase        string            `json:",omitempty"`
	Timeout      bool              `json:",omitempty"`
	Retries      int               `json:",omitempty"`
	Tags         map[string]string `json:",omitempty"`
}
type Fields struct {
	tail                                                             *tailBuffer
	Extra                                                            Extra
	Trace, Span, Parent, User, Agent, Function, Resource, Task, Code string
}
type Event struct {
	Fields
	Project, Service, Kind, Name, Level, Message string
	At                                           int64
	Value                                        float64
	Failed                                       bool
}
type Config struct {
	// IncidentDebug buffers DEBUG inside Start without delaying normal INFO logs.
	IncidentDebug     bool
	HeartbeatInterval time.Duration
	Sampling          *Sampling
	DynamicDebug      bool
	// Optional private per-instance directory. A zero limit defaults to 64 MiB.
	SpoolDir   string
	SpoolBytes int64
	// LogsOnly keeps span context and completion logs without sending measurements.
	LogsOnly                                      bool
	Project, Service, Endpoint, Level, LocalLevel string
	Capacity                                      int
}
type Client struct {
	replayOK, replayFailed atomic.Uint64
	buffered               atomic.Int64
	sampled                atomic.Uint64
	debug                  atomic.Pointer[[]DebugRule]
	pending                atomic.Int64
	cfg                    Config
	remoteRank, localRank  int
	normal                 *eventQueue
	critical               chan *Event
	fallback               chan string
	stop, done             chan struct{}
	mu                     sync.RWMutex
	closed                 bool
	dropped                atomic.Uint64
	queuedBytes            atomic.Int64
	http                   *http.Client
}

var global atomic.Pointer[Client]

func Init(project, service string) func() {
	c := New(Config{
		IncidentDebug:     os.Getenv("WATCHTOWER_INCIDENTS") != "off",
		HeartbeatInterval: envHeartbeat(),
		Sampling:          envSampling(),
		DynamicDebug:      os.Getenv("WATCHTOWER_DYNAMIC_DEBUG") != "off",
		SpoolDir:          os.Getenv("WATCHTOWER_SPOOL_DIR"),
		LogsOnly:          os.Getenv("WATCHTOWER_LOGS_ONLY") == "1",
		Project:           project,
		Service:           service,
		Endpoint:          os.Getenv("WATCHTOWER_URL"),
		Level:             os.Getenv("WATCHTOWER_LEVEL"),
		LocalLevel:        os.Getenv("WATCHTOWER_LOCAL_LEVEL"),
	})
	global.Store(c)
	return func() { global.CompareAndSwap(c, nil); c.Close() }
}
func New(cfg Config) *Client {
	if cfg.Capacity < 1 {
		cfg.Capacity = 32768
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = "http://127.0.0.1:8787"
	}
	if cfg.Level == "" {
		cfg.Level = "INFO"
	}
	if cfg.LocalLevel == "" {
		cfg.LocalLevel = "OFF"
	}
	c := &Client{cfg: cfg, remoteRank: rank(cfg.Level), localRank: rank(cfg.LocalLevel), fallback: make(chan string, 64), normal: newQueue(cfg.Capacity), critical: make(chan *Event, 256), stop: make(chan struct{}), done: make(chan struct{}), http: &http.Client{Timeout: 650 * time.Millisecond}}
	go func() {
		for {
			select {
			case msg := <-c.fallback:
				fmt.Fprintln(os.Stderr, "[watchtower] ERROR", msg)
			case <-c.done:
				return
			}
		}
	}()
	if cfg.DynamicDebug && cfg.Endpoint != "off" && c.remoteRank > 0 && c.remoteRank < 9 {
		go c.pollDebug()
	}
	go c.loop()
	if cfg.HeartbeatInterval >= time.Second && cfg.Endpoint != "off" && !cfg.LogsOnly {
		c.Heartbeat("sdk")
		go c.heartbeats()
	}
	return c
}
func (c *Client) Dropped() uint64 { return c.dropped.Load() }
func (c *Client) Close() {
	c.mu.Lock()
	if !c.closed {
		c.closed = true
		close(c.stop)
	}
	c.mu.Unlock()
	// No further publishes can increase queuedBytes after stop. A large
	// backlog can take several seconds to drain even on a healthy receiver.
	// Keep the two-second stall check and cap the total wait at ten seconds.
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	remaining := c.queuedBytes.Load()
drain:
	for window := 1; ; window++ {
		select {
		case <-c.done:
			break drain
		case <-tick.C:
			n := c.queuedBytes.Load()
			if window >= 5 || n >= remaining {
				fmt.Fprintf(os.Stderr, "Watchtower flush timeout, queuedBytes=%d\n", n)
				break drain
			}
			remaining = n
		}
	}
	if n := c.Dropped(); n > 0 {
		fmt.Fprintf(os.Stderr, "Watchtower dropped=%d\n", n)
	}
}
func id() string { var b [12]byte; rand.Read(b[:]); return hex.EncodeToString(b[:]) }

type key struct{}
type clientKey struct{}

func clientFor(ctx context.Context) *Client {
	if c, ok := ctx.Value(clientKey{}).(*Client); ok {
		return c
	}
	return global.Load()
}

// Bind this client to the call tree, including package-level Record* helpers.
// A nested, explicitly different client must own its own tail buffer.
func (c *Client) bind(ctx context.Context) context.Context {
	if bound, _ := ctx.Value(clientKey{}).(*Client); bound == c {
		return ctx
	}
	if f := Get(ctx); f.tail != nil && clientFor(ctx) != c {
		f.tail = nil
		ctx = With(ctx, f)
	}
	return context.WithValue(ctx, clientKey{}, c)
}
func (c *Client) Start(ctx context.Context, kind, name string) (context.Context, func(error)) {
	return Start(c.bind(ctx), kind, name)
}
func (c *Client) StartOutcome(ctx context.Context, kind, name string) (context.Context, func(Outcome)) {
	return StartOutcome(c.bind(ctx), kind, name)
}

func With(ctx context.Context, f Fields) context.Context { return context.WithValue(ctx, key{}, f) }
func Get(ctx context.Context) Fields                     { f, _ := ctx.Value(key{}).(Fields); return f }

type Logger struct {
	c *Client
	f Fields
}

func FromContext(ctx context.Context) Logger             { return clientFor(ctx).FromContext(ctx) }
func (c *Client) FromContext(ctx context.Context) Logger { return Logger{c, Get(ctx)} }
func rank(s string) int {
	switch strings.ToUpper(s) {
	case "OFF":
		return 9
	case "ERROR":
		return 3
	case "WARN":
		return 2
	case "INFO":
		return 1
	}
	return 0
}
func (l Logger) Write(level, format string, args ...any) { l.write(level, format, args...) }
func (l Logger) write(level, format string, args ...any) {
	if l.c == nil {
		return
	}
	level = strings.ToUpper(level)
	if level != "DEBUG" && level != "INFO" && level != "WARN" && level != "ERROR" {
		return
	}
	remote, local := l.enabled(level)
	if !remote && !local {
		return
	}
	msg := format
	if len(args) > 0 {
		msg = fmt.Sprintf(format, args...)
	}
	if local {
		fmt.Fprintln(os.Stderr, "[watchtower]", level, Redact(msg))
	}
	if remote {
		if level == "ERROR" {
			l.site()
		}
		l.c.enqueue(Event{Fields: l.f, Kind: "log", Level: level, Message: msg})
	}
}

// Record a basename and line for errors, never an absolute developer path.
func (l *Logger) site() {
	if l.f.Extra.Site != "" {
		return
	}
	if _, file, line, ok := runtime.Caller(3); ok {
		l.f.Extra.Site = fmt.Sprintf("%s:%d", filepath.Base(file), line)
	}
}
func (l Logger) Debugf(s string, a ...any) { l.Write("DEBUG", s, a...) }
func (l Logger) Warnf(s string, a ...any)  { l.Write("WARN", s, a...) }
func (l Logger) Infof(s string, a ...any)  { l.Write("INFO", s, a...) }
func (l Logger) Errorf(s string, a ...any) { l.write("ERROR", s, a...) }
func Metric(ctx context.Context, name string, v float64) {
	if c := clientFor(ctx); c != nil {
		c.enqueue(Event{Fields: Get(ctx), Kind: "metric", Name: name, Value: v})
	}
}
func Start(ctx context.Context, kind, name string) (context.Context, func(error)) {
	ctx, done := StartOutcome(ctx, kind, name)
	return ctx, func(err error) { done(Outcome{Err: err}) }
}

// StartOutcome preserves Start's context and sampling semantics while allowing
// the caller to report handled failures and an independent business result.
func StartOutcome(ctx context.Context, kind, name string) (context.Context, func(Outcome)) {
	f := Get(ctx)
	if f.Trace == "" {
		f.Trace = id()
	}
	f.Parent, f.Span = f.Span, id()
	if kind == "agent" {
		f.Agent = name
	}
	if kind == "function" {
		f.Function = name
	}
	c := clientFor(ctx)
	root := c != nil && f.tail == nil && c.cfg.Endpoint != "off" && c.remoteRank < 9 && (c.cfg.Sampling != nil || c.cfg.IncidentDebug)
	if root {
		percent := 0
		if c.cfg.Sampling != nil {
			percent = c.cfg.Sampling.Percent
		}
		f.tail = newTail(f.Trace, percent)
		f.tail.root = f.Span
		f.tail.debugOnly = c.cfg.Sampling == nil
	}
	ctx = With(ctx, f)
	start := time.Now()
	var ended atomic.Bool
	return ctx, func(o Outcome) {
		if c == nil || ended.Swap(true) {
			return
		}
		if root {
			defer func() { c.finishTail(f.tail, time.Since(start)) }()
		}
		f.Extra.Started = start.UnixMilli()
		e := Event{Fields: f, Name: name, Kind: kind, Value: float64(time.Since(start)) / 1e6}
		e.complete(o)
		if e.Failed || e.noteworthy() {
			f.tail.retain()
		}
		c.enqueue(e)
		e.Kind = "log"
		e.Extra.Completion = !c.cfg.LogsOnly
		e.Level = "INFO"
		if e.noteworthy() {
			e.Level = "WARN"
		}
		if e.Failed {
			e.Level = "ERROR"
		}
		r := rank(e.Level)
		if r >= c.remoteRank || r >= c.localRank {
			e.Message = fmt.Sprintf("%s %s %.2f ms", kind, name, e.Value)
			if r >= c.localRank {
				fmt.Fprintln(os.Stderr, "[watchtower]", e.Level, Redact(e.Message))
			}
			if r >= c.remoteRank {
				c.enqueue(e)
			}
		}
	}
}

type Code string

func (e Code) Error() string { return string(e) }

var pool = sync.Pool{New: func() any { return new(Event) }}

func size(e *Event) int64 {
	n := len(e.Extra.Site) + len(e.Extra.ErrorType) + len(e.Extra.Scope) + len(e.Extra.Status) + len(e.Extra.Business) + len(e.Extra.Reason) + len(e.Extra.Session) + len(e.Extra.Payload) + len(e.Extra.Phase)
	for k, v := range e.Extra.Tags {
		n += len(k) + len(v) + 8
	}
	return int64(n + len(e.Message) + len(e.Name) + len(e.User) + len(e.Resource) + len(e.Agent) + len(e.Function) + len(e.Task) + len(e.Trace) + len(e.Code) + len(e.Parent) + len(e.Span) + 320)
}
func (c *Client) release(e *Event) {
	c.queuedBytes.Add(-size(e))
	*e = Event{}
	pool.Put(e)
}
func (c *Client) enqueue(e Event) {
	if len(e.Extra.Payload) > 0 {
		data, err := CleanPayload(e.Extra.Payload)
		if err != nil {
			e.tail.invalid()
			c.dropped.Add(1)
			return
		}
		e.Extra.Payload = data
	}
	c.enqueueClean(e)
}
func (c *Client) enqueueClean(e Event) {
	if c.cfg.Endpoint == "off" || (c.cfg.LogsOnly && e.Kind != "log") {
		return
	}
	// Validate each record before batching so one invalid context cannot
	// cause the receiver to reject hundreds of unrelated messages.
	if len(e.Extra.Tags) > 0 {
		tags := make(map[string]string, len(e.Extra.Tags))
		for k, v := range e.Extra.Tags {
			tags[k] = v
		}
		e.Extra.Tags = tags
	}
	e.Redact()
	if !e.ValidFields() {
		e.tail.invalid()
		c.dropped.Add(1)
		return
	}
	e.Project, e.Service, e.At = c.cfg.Project, c.cfg.Service, time.Now().UnixMilli()
	if len(e.Message) > 16384 {
		cut := 16384
		for cut > 0 && !utf8.RuneStart(e.Message[cut]) {
			cut--
		}
		e.Message = e.Message[:cut] + "…"
	}
	if c.capture(&e) {
		return
	}
	e.tail = nil
	c.publish(e)
}
func (c *Client) publish(e Event) {
	urgent := e.Failed || e.Level == "ERROR"
	c.mu.RLock()
	defer c.mu.RUnlock()
	if !c.closed {
		budget := int64(32 << 20)
		if urgent {
			budget += 4 << 20
		}
		n := size(&e)
		if c.queuedBytes.Add(n) <= budget {
			item := pool.Get().(*Event)
			*item = e
			if urgent {
				select {
				case c.critical <- item:
					return
				default:
				}
			}
			// Preserve error bursts when the priority queue is full but normal slots remain.
			if c.normal.push(item) {
				return
			}
			c.release(item)
		} else {
			c.queuedBytes.Add(-n)
		}
	}
	c.dropped.Add(1)
	if e.Level == "ERROR" && c.localRank > 3 {
		select {
		case c.fallback <- e.Message:
		default:
		}
	}
}
func (c *Client) loop() {
	defer close(c.done)
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	batch := make([]*Event, 0, 256)
	var blockedUntil time.Time
	disk := openSpool(c.cfg)
	if disk != nil {
		for _, b := range disk.queue {
			c.pending.Add(int64(b.count))
		}
	}
	flush := func() {
		if len(batch) == 0 {
			return
		}
		defer func() {
			for i, e := range batch {
				c.release(e)
				batch[i] = nil
			}
			batch = batch[:0]
		}()
		if disk != nil || time.Now().After(blockedUntil) {
			data, err := json.Marshal(batch)
			if err == nil {
				token := id()
				status := temporary
				if time.Now().After(blockedUntil) {
					status = c.send(data, token)
					if status == temporary {
						time.Sleep(80 * time.Millisecond)
						status = c.send(data, token)
					}
					if status == delivered {
						return
					}
					if status == temporary {
						blockedUntil = time.Now().Add(300 * time.Millisecond)
					}
				}
				if status == temporary && disk.save(data, token, len(batch)) {
					c.pending.Add(int64(len(batch)))
					return
				}
			}
		}
		c.dropped.Add(uint64(len(batch)))
		for _, e := range batch {
			if e.Level == "ERROR" && c.localRank > 3 {
				fmt.Fprintln(os.Stderr, "[watchtower] ERROR", e.Message)
			}
		}
	}
	// A single byte can occupy six bytes in JSON. Leave headroom for
	// escaping and field names under the HTTP receiver's 8 MiB limit.
	const maxRaw = 1 << 20
	var raw int64
	appendItem := func(e *Event) {
		n := size(e) + int64(len(e.Project)+len(e.Service)+len(e.Kind)+len(e.Level))
		if raw+n > maxRaw {
			flush()
			raw = 0
		}
		batch = append(batch, e)
		raw += n
		if len(batch) == cap(batch) {
			flush()
			raw = 0
		}
	}
	onTick := func() {
		flush()
		raw = 0
		if time.Now().After(blockedUntil) && !c.replay(disk) {
			blockedUntil = time.Now().Add(time.Second)
		}
	}
	for {
		select {
		case <-tick.C:
			onTick()
		default:
		}
		select {
		case e := <-c.critical:
			appendItem(e)
		default:
			if item := c.normal.next(); item != nil {
				appendItem(item)
				continue
			}
			select {
			case e := <-c.critical:
				appendItem(e)
			case <-c.normal.wake:
			case <-tick.C:
				onTick()
			case <-c.stop:
				// Close excludes all further sends before signalling stop.
				for len(c.critical) > 0 {
					appendItem(<-c.critical)
				}
				for item := c.normal.pop(); item != nil; item = c.normal.pop() {
					appendItem(item)
				}
				flush()
				return
			}
		}
	}
}
