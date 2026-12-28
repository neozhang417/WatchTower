package model

import (
	"database/sql"
	"math"
	"sort"
	"strings"
	wt "watchtower.local/sdk/log"
)

var allowed = map[string]bool{"heartbeat": true, "task": true, "wait": true, "rag": true, "llm": true, "in": true, "agent": true, "function": true, "out": true, "metric": true, "resource": true, "log": true}

type Rule struct{ Project, Service, Name, Code string }

func Allowed(k string) bool { return allowed[k] }

type Row struct {
	wt.Event
	ID      int64
	Ignored bool
}
type Stats struct {
	Label                                               string
	Inactive, BusinessSuccess, BusinessFailed, Degraded int
	Timeouts, Retries                                   int
	Count, Failed, Ignored, Success                     int
	P95, P99, Avg, Max                                  float64
	values                                              []float64
}

func (s *Stats) Add(e Row) {
	s.Count++
	if e.Extra.Business == wt.Success {
		s.BusinessSuccess++
	}
	if e.Extra.Business == wt.Failure {
		s.BusinessFailed++
	}
	if e.Extra.Status == wt.Degraded {
		s.Degraded++
	}
	if e.Ignored {
		s.Ignored++
		return
	}
	if e.Extra.Status == wt.Skipped || e.Extra.Status == wt.Cancelled {
		s.Inactive++
		return
	}
	if e.Extra.Timeout || e.Extra.Status == wt.Timeout || strings.EqualFold(e.Code, "TIMEOUT") {
		s.Timeouts++
	}
	if e.Extra.Status == wt.Retry && e.Extra.Retries == 0 {
		s.Retries++
	}
	s.Retries += e.Extra.Retries
	if e.Failed {
		s.Failed++
	} else {
		s.Success++
	}
	s.values = append(s.values, e.Value)
	s.Avg += e.Value
}
func (s *Stats) Finish() {
	n := len(s.values)
	if n == 0 {
		return
	}
	sort.Float64s(s.values)
	s.P95 = s.values[int(math.Ceil(.95*float64(n)))-1]
	s.P99 = s.values[int(math.Ceil(.99*float64(n)))-1]
	s.Max = s.values[n-1]
	s.Avg /= float64(n)
	s.values = nil
}
func Field(e Row, k string) string {
	if strings.HasPrefix(k, "tag.") {
		return e.Extra.Tags[k[4:]]
	}
	switch k {
	case "business":
		return e.Extra.Business
	case "status":
		if e.Extra.Status == "" {
			if e.Failed {
				if e.Code == "TIMEOUT" || e.Extra.Timeout {
					return wt.Timeout
				}
				return wt.Failure
			}
			return wt.Success
		}
		return e.Extra.Status
	case "name":
		return e.Name
	case "service":
		return e.Service
	case "agent":
		return e.Agent
	case "func":
		return e.Function
	case "user":
		return e.User
	case "resource":
		return e.Resource
	case "task":
		return e.Task
	case "code":
		return e.Code
	case "level":
		return e.Level
	case "trace":
		return e.Trace
	case "span":
		return e.Span
	case "parent":
		return e.Parent
	}
	return ""
}

type Alarm struct {
	ID                                int64
	Project, Service, Signal, Keyword string
	Threshold                         float64
	Minutes                           int
	Active                            bool
	Muted, Changed, Created           int64
	Last                              sql.NullFloat64
}
type Transition struct {
	ID, Rule, At                    int64
	Service, Signal, Keyword, State string
	Value                           float64
}
