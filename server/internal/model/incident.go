package model

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	wt "watchtower.local/sdk/log"
)

// Ignore volatile values, retaining the exact error code, service and call
// site as separate dimensions. Never use the raw text as a URL parameter.
var variableText = regexp.MustCompile(`(?i)[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}|\b[0-9a-f]{16,}\b|0x[0-9a-f]+|[0-9]{4}-[0-9]{2}-[0-9]{2}[T ][0-9:.+-]+Z?|[0-9]+(\.[0-9]+)?`)
var variableID = regexp.MustCompile(`(?i)\b((?:user|task|timer|request|trace|span|session|doc)[_-]?id)\s*[:=]\s*[^\s,;，]+`)

func normalized(s string) string {
	s = variableID.ReplaceAllString(s, "$1=?")
	return strings.Join(strings.Fields(variableText.ReplaceAllString(s, "#")), " ")
}
func Clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "") + "…"
}
func UsableTrace(s string) bool { return s != "" && s == strings.TrimSpace(s) && s != Hidden }
func Exceptional(e wt.Event) bool {
	return !e.Extra.Completion && (e.Failed || e.Level == "ERROR" || e.Extra.Business == wt.Failure || e.Extra.Status == wt.Degraded)
}

type Signature struct{ Service, Kind, Site, Class, Code, Pattern string }

func Describe(e wt.Event) Signature {
	site := e.Extra.Site
	if site == "" {
		site = e.Function
	}
	if site == "" {
		site = e.Agent
	}
	if e.Name != "" && e.Name != site {
		site = strings.TrimSpace(site + " " + normalized(e.Name))
	}
	class := e.Extra.ErrorType
	if class == "" {
		class = e.Extra.Status
	}
	if class == "" {
		class = "ERROR"
	}
	if e.Extra.Business == wt.Failure {
		class += " · 业务失败"
	}
	message := e.Extra.Reason
	if e.Kind == "log" {
		message = e.Message
	}
	return Signature{e.Service, e.Kind, Clip(site, 512), class, e.Code, Clip(normalized(message), 512)}
}
func (s Signature) ID() string {
	raw, _ := json.Marshal(s)
	return fmt.Sprintf("%x", sha256.Sum256(raw))
}

const Hidden = "[敏感内容已隐藏]"
