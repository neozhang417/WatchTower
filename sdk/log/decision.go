package log

import "encoding/json"

// Decision describes a single question direction, not an individual search RPC.
// Source is document, fallback (LLM after retrieval), or bypass (no retrieval).
type Decision struct {
	Source     string
	Reason     string
	Routes     []Route
	AfterDedup int
	Rerank     *Route `json:",omitempty"`
	SelectedBy []string
}
type Route struct {
	Name, Status, Reason string
	Hits                 int
	Millis               float64
}

func (s Route) valid() bool {
	return len(s.Name) > 0 && len(s.Name) <= 128 && len(s.Reason) <= 512 &&
		(s.Status == Success || s.Status == Failure || s.Status == Timeout || s.Status == Skipped || s.Status == Degraded) &&
		s.Hits >= 0 && s.Hits <= 1e9 && s.Millis >= 0 && s.Millis <= 86400000
}
func (s Route) degraded() bool { return s.Status != Success && s.Status != Skipped }

func (d Decision) valid(docs []Candidate) bool {
	if len(d.Reason) > 512 || len(d.Routes) > 32 || len(d.SelectedBy) > 32 || d.AfterDedup < 0 {
		return false
	}
	if d.Source == "bypass" {
		return len(docs) == 0 && len(d.Routes) == 0 && d.AfterDedup == 0 && d.Rerank == nil && len(d.SelectedBy) == 0
	}
	if d.Source != "document" && d.Source != "fallback" || len(d.Routes) == 0 {
		return false
	}
	if d.Rerank != nil && !d.Rerank.valid() {
		return false
	}
	sources := map[string]int{}
	var hits int64
	attempted := false
	for _, s := range d.Routes {
		if _, seen := sources[s.Name]; seen || !s.valid() {
			return false
		}
		if s.Status != Skipped {
			attempted = true
		} else if s.Hits > 0 {
			return false
		}
		hits += int64(s.Hits)
		sources[s.Name] = s.Hits
	}
	if !attempted || int64(d.AfterDedup) > hits || len(docs) > d.AfterDedup {
		return false
	}
	selected := 0
	for _, c := range docs {
		if c.Selected {
			selected++
		}
	}
	if d.Source == "fallback" {
		return selected == 0 && len(d.SelectedBy) == 0
	}
	if selected != 1 || len(d.SelectedBy) == 0 {
		return false
	}
	for _, name := range d.SelectedBy {
		if sources[name] <= 0 {
			return false
		}
		delete(sources, name)
	}
	return true
}

// PrepareAnalysis derives the same decision status on direct HTTP and SDK
// ingestion, including when no outer span reports the handled error.
func (e *Event) PrepareAnalysis() {
	if e.Kind == "wait" {
		switch e.Name {
		case "quit":
			e.Extra.Status = Cancelled
		case "timeout":
			e.Extra.Status = Timeout
			e.Failed = true
		case "disconnected", "error":
			e.Extra.Status = Failure
			e.Failed = true
		default:
			e.Extra.Status = Success
		}
	}
	if e.Kind != "rag" {
		return
	}
	var r Retrieval
	if json.Unmarshal(e.Extra.Payload, &r) != nil || r.Decision == nil {
		return
	}
	d := r.Decision
	s := Success
	if d.Source == "bypass" {
		s = Skipped
	} else if d.Source == "fallback" || d.Rerank != nil && d.Rerank.degraded() {
		s = Degraded
	}
	for _, route := range d.Routes {
		if route.degraded() {
			s = Degraded
		}
	}
	e.Extra.Status = s
	e.Extra.Reason = d.Reason
}
