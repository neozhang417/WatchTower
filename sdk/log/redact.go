package log

import (
	"regexp"
	"strings"
)

var sensitive = regexp.MustCompile(`(?i)(password|passwd|authorization|cookie|secret|api[_-]?key|token|access[_-]?key|dsn|credential|resume(?:[_-]?(?:text|content|raw))?|简历(?:原文|内容)?)["'\s]*[:=：]`)
var dsn = regexp.MustCompile(`[^\s:]+:[^\s]+@(tcp|unix)\(|://[^/ ]+:[^/ ]+@|(?i)bearer\s`)

// Redact masks common credential patterns and labelled resume content.
func Redact(s string) string {
	if (strings.ContainsAny(s, ":=：") && sensitive.MatchString(s)) ||
		((strings.Contains(s, "@") || strings.ContainsAny(s, "bB")) && dsn.MatchString(s)) {
		return "[敏感内容已隐藏]"
	}
	return strings.ToValidUTF8(s, "�")
}

// Redact checks both indexed fields and the log body.
func (e *Event) Redact() {
	for k, v := range e.Extra.Tags {
		if sensitive.MatchString(k + "=") {
			delete(e.Extra.Tags, k)
		} else {
			e.Extra.Tags[k] = Redact(v)
		}
	}
	for _, field := range []*string{&e.Extra.Scope, &e.Extra.Site, &e.Extra.ErrorType, &e.Extra.Reason, &e.Extra.Session, &e.Name, &e.Message, &e.Trace, &e.Span, &e.Parent, &e.User, &e.Agent, &e.Function, &e.Resource, &e.Task, &e.Code} {
		if *field != "" {
			*field = Redact(*field)
		}
	}
}

// ValidFields enforces the byte limits shared by sender and receiver.
func (e *Event) ValidFields() bool {
	x := e.Extra
	if e.Trace != strings.TrimSpace(e.Trace) || len(x.Site) > 256 || len(x.ErrorType) > 256 || len(x.Scope) > 255 || x.Capture != nil && !x.Capture.valid() {
		return false
	}
	if (x.Status != "" && (!ValidStatus(x.Status) || (x.Status == Failure || x.Status == Timeout) != e.Failed)) ||
		(x.Business != "" && !ValidBusiness(x.Business)) || len(x.Reason) > 512 || (x.HTTPStatus != 0 && (x.HTTPStatus < 100 || x.HTTPStatus > 599)) {
		return false
	}
	if len(e.Extra.Session) > 128 || e.Extra.Round < 0 {
		return false
	}
	if e.Extra.Phase != "" && e.Extra.Phase != "input" && e.Extra.Phase != "step" && e.Extra.Phase != "output" {
		return false
	}
	if e.Extra.Retries < 0 || e.Extra.Retries > 1000000 || len(e.Extra.Tags) > 16 {
		return false
	}
	for k, v := range e.Extra.Tags {
		if !ValidTag(k) || len(v) > 512 {
			return false
		}
	}
	return !(len(e.Trace) > 255 || len(e.Span) > 255 || len(e.Parent) > 255 ||
		len(e.User) > 4096 || len(e.Resource) > 4096 || len(e.Name) > 4096 || len(e.Code) > 4096 || len(e.Function) > 4096 || len(e.Task) > 4096 || len(e.Agent) > 4096)
}

var tagKey = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,47}$`)

// ValidTag is the common key syntax for ingestion and JSON paths.
func ValidTag(key string) bool { return tagKey.MatchString(key) }
