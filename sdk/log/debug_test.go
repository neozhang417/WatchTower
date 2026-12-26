package log

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPayloadBounds(t *testing.T) {
	raw := json.RawMessage(`{"hits":[{"password":"fixture","text":"Bearer fixture","嵌套":{"resume_text":"fixture"}}],"id":9007199254740993,"ok":true,"empty":null}`)
	clean, err := CleanPayload(raw)
	if err != nil || strings.Contains(string(clean), "fixture") || !strings.Contains(string(clean), "9007199254740993") {
		t.Fatal(string(clean), err)
	}
	for _, bad := range []string{strings.Repeat("[", 35) + "0" + strings.Repeat("]", 35), `"` + strings.Repeat("a", 65536) + `"`, "{"} {
		if _, err := CleanPayload([]byte(bad)); err == nil {
			t.Error("accepted malformed or oversized payload")
		}
	}
}

func TestDebugMatching(t *testing.T) {
	c := New(Config{Project: "demo", Service: "api"})
	defer c.Close()
	l := c.FromContext(With(context.Background(), Fields{User: "u", Agent: "a", Function: "f"}))
	if l.DebugEnabled() || l.Input(make(chan int)) != nil {
		t.Fatal("disabled debug marshalled input")
	}
	rule := DebugRule{Project: "demo", Service: "api", User: "u", Agent: "a", Function: "f", Expires: time.Now().Add(time.Minute).UnixMilli()}
	c.debug.Store(&[]DebugRule{rule})
	if !l.DebugEnabled() || l.Input(make(chan int)) == nil {
		t.Fatal("debug not enabled")
	}
	for _, key := range []string{"User", "Agent", "Function", "Service", "Project", "Expired"} {
		x := rule
		switch key {
		case "User":
			x.User = "other"
		case "Agent":
			x.Agent = "other"
		case "Function":
			x.Function = "other"
		case "Service":
			x.Service = "other"
		case "Project":
			x.Project = "other"
		case "Expired":
			x.Expires = 1
		}
		c.debug.Store(&[]DebugRule{x})
		if l.DebugEnabled() {
			t.Fatal(key)
		}
	}
}
