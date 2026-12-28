package service

import (
	"context"
	"encoding/json"
	"io"
	"regexp"
	"strings"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/model"
)

type scopeData struct {
	received int
	report   *wt.Capture
}
type SceneReport struct {
	Events, Scopes, Unverified, Missing, MissingParents, MissingSpans int
	Lost                                                              wt.Capture
	Truncated                                                         bool
}
type Coverage struct {
	SceneReport
	scopes                   map[string]*scopeData
	spans, parents, attached map[string]bool
}

func (c *Coverage) Observe(e model.Row) {
	c.Events++
	if c.scopes == nil {
		c.scopes = map[string]*scopeData{}
		c.spans = map[string]bool{}
		c.parents = map[string]bool{}
		c.attached = map[string]bool{}
	}
	if e.Parent != "" {
		c.parents[e.Parent] = true
	}
	call := e.Kind == "in" || e.Kind == "out" || e.Kind == "function" || e.Kind == "agent"
	if e.Span != "" {
		if call {
			c.spans[e.Span] = true
		} else {
			c.attached[e.Span] = true
		}
	}
	id := e.Extra.Scope
	if id == "" {
		if !e.Extra.Completion {
			c.Unverified++
		}
		return
	}
	key := e.Service + "\x00" + id
	s := c.scopes[key]
	if s == nil {
		s = &scopeData{}
		c.scopes[key] = s
	}
	s.received++
	if m := e.Extra.Capture; m != nil && id == e.Span {
		s.report = m
	}
}
func (c *Coverage) Result() SceneReport {
	r := c.SceneReport
	for id := range c.parents {
		if !c.spans[id] {
			r.MissingParents++
		}
	}
	for id := range c.attached {
		if !c.spans[id] {
			r.MissingSpans++
		}
	}
	for _, s := range c.scopes {
		m := s.report
		if m == nil {
			r.Unverified += s.received
			continue
		}
		r.Scopes++
		r.Missing += max(0, m.Expected-s.received)
		if s.received > m.Expected {
			r.Unverified += s.received - m.Expected
		}
		r.Lost.Input += m.Input
		r.Lost.Step += m.Step
		r.Lost.Output += m.Output
		r.Lost.Log += m.Log
		r.Lost.Invalid += m.Invalid
	}
	return r
}

// Export adds a second privacy pass over old as well as new data. Replace
// common personal fields and prompt text; keep structural IDs for navigation.
var privateKey = regexp.MustCompile(`(?i)^(user([_-]?id)?|session([_-]?id)?|full[_-]?name|email|phone|mobile|address|prompt|system[_-]?prompt|question|answer|query|messages|简历|姓名|邮箱|电话|手机号|身份证)$`)
var contact = regexp.MustCompile(`(?i)[a-z0-9._%+-]+@[a-z0-9.-]+\.[a-z]{2,}|\b1[3-9][0-9]{9}\b`)

const hidden = "[敏感内容已隐藏]"

var privateText = regexp.MustCompile(`(?i)(user[_-]?id|session[_-]?id|query|answer|question|prompt|phone|mobile|address|简历|姓名|邮箱|电话|手机号|身份证)["'\s]*[:=：]`)

func scrub(s string) string {
	if privateText.MatchString(s) {
		return hidden
	}
	return contact.ReplaceAllString(wt.Redact(s), hidden)
}
func scrubValue(x any) any {
	switch v := x.(type) {
	case map[string]any:
		clean := make(map[string]any, len(v))
		for k, child := range v {
			if privateKey.MatchString(k) || wt.Redact(k+"=") != k+"=" || scrub(k) != k {
				clean[scrub(k)] = hidden
			} else {
				clean[k] = scrubValue(child)
			}
		}
		return clean
	case []any:
		for i, child := range v {
			v[i] = scrubValue(child)
		}
	case string:
		return scrub(v)
	}
	return x
}
func ScrubRow(e *model.Row) {
	e.Redact()
	if e.User != "" {
		e.User = hidden
	}
	if e.Extra.Session != "" {
		e.Extra.Session = hidden
	}
	for _, s := range []*string{&e.Level, &e.Message, &e.Agent, &e.Name, &e.Function, &e.Task, &e.Resource, &e.Trace, &e.Span, &e.Parent, &e.Code, &e.Extra.Reason, &e.Extra.ErrorType, &e.Extra.Site, &e.Extra.Scope} {
		*s = scrub(*s)
	}
	for k, v := range e.Extra.Tags {
		if privateKey.MatchString(k) {
			delete(e.Extra.Tags, k)
		} else {
			e.Extra.Tags[k] = scrub(v)
		}
	}
	if len(e.Extra.Payload) > 0 {
		d := json.NewDecoder(strings.NewReader(string(e.Extra.Payload)))
		d.UseNumber()
		var value any
		if d.Decode(&value) != nil {
			e.Extra.Payload = json.RawMessage(`"已省略"`)
			return
		}
		e.Extra.Payload, _ = json.Marshal(scrubValue(value))
	}
}

func (a *Service) Scene(ctx context.Context, p, id string, export bool, out io.Writer) (any, error) {
	if a.cfg.Projects[p] == nil || !model.UsableTrace(id) || len(id) > 255 || wt.Redact(id) != id {
		return nil, model.Invalid("invalid trace")
	}
	rows, err := a.repo.Scene(ctx, p, id)
	if err != nil {
		return nil, model.Failure("scene query failed")
	}
	defer rows.Close()

	state := Coverage{}
	list := []model.Row{}
	budget := a.cfg.TraceMiB << 20
	enc := json.NewEncoder(out)
	for rows.Next() {
		e, err := rows.Event()
		if err != nil {
			state.Truncated = true
			break
		}
		if !export {
			budget -= len(e.Extra.Payload) + len(e.Message)
			if budget < 0 || len(list) >= a.cfg.TraceRows {
				state.Truncated = true
				break
			}
			state.Observe(e)
			list = append(list, e)
			continue
		}
		if state.Events == 0 {
			io.WriteString(out, `{"schema":1,"rows":[`)
		} else {
			io.WriteString(out, ",")
		}
		state.Observe(e)
		ScrubRow(&e)
		if err := enc.Encode(e); err != nil {
			return nil, err
		}
	}
	if rows.Err() != nil {
		state.Truncated = true
	}
	if state.Events == 0 && state.Truncated {
		return nil, model.Failure("scene read failed")
	}
	if state.Events == 0 && !state.Truncated {
		return nil, model.Missing("trace not found")
	}
	if export {
		io.WriteString(out, `],"report":`)
		if enc.Encode(state.Result()) == nil {
			io.WriteString(out, "}")
		}
		return nil, nil
	}
	return map[string]any{"rows": list, "truncated": state.Truncated, "report": state.Result()}, nil
}
