package log

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

const maxPayload = 64 << 10

var ErrPayload = errors.New("watchtower: invalid JSON, nesting exceeds 32 levels or payload exceeds 64 KiB")

// CleanPayload is shared by the SDK and the receiver. Preserve JSON numbers
// while masking sensitive keys even in arrays of nested objects.
func CleanPayload(raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if len(raw) > maxPayload || !json.Valid(raw) {
		return nil, ErrPayload
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var value any
	if d.Decode(&value) != nil {
		return nil, ErrPayload
	}
	var walk func(any, int) (any, error)
	walk = func(v any, depth int) (any, error) {
		if depth > 32 {
			return nil, ErrPayload
		}
		switch x := v.(type) {
		case map[string]any:
			for k, item := range x {
				if sensitive.MatchString(k+"=") || Redact(k) != k {
					delete(x, k)
					if Redact(k) == k {
						x[k] = "[敏感内容已隐藏]"
					}
					continue
				}
				clean, err := walk(item, depth+1)
				if err != nil {
					return nil, err
				}
				x[k] = clean
			}
		case []any:
			for i, item := range x {
				clean, err := walk(item, depth+1)
				if err != nil {
					return nil, err
				}
				x[i] = clean
			}
		case string:
			return Redact(x), nil
		}
		return v, nil
	}
	clean, err := walk(value, 0)
	if err != nil {
		return nil, err
	}
	out, err := json.Marshal(clean)
	if err != nil || len(out) > maxPayload {
		return nil, ErrPayload
	}
	return out, nil
}

// Structured records a snapshot of a JSON-compatible value.
func (l Logger) Structured(level, message string, value any) error {
	return l.record(level, "", message, value)
}
func (l Logger) Input(value any) error             { return l.record("DEBUG", "input", "输入", value) }
func (l Logger) Step(name string, value any) error { return l.record("DEBUG", "step", name, value) }
func (l Logger) Output(value any) error            { return l.record("DEBUG", "output", "输出", value) }

func (l Logger) record(level, phase, message string, value any) error {
	level = strings.ToUpper(level)
	if level != "DEBUG" && level != "INFO" && level != "WARN" && level != "ERROR" {
		return errors.New("watchtower: invalid level")
	}
	remote, local := l.enabled(level)
	if !remote && !local {
		return nil
	}
	data, err := json.Marshal(value)
	if err != nil {
		l.f.tail.invalid()
		return ErrPayload
	}
	data, err = CleanPayload(data)
	if err != nil {
		l.f.tail.invalid()
		return err
	}
	if local {
		fmt.Fprintln(os.Stderr, "[watchtower]", level, Redact(message), string(data))
	}
	if remote {
		if level == "ERROR" {
			l.site()
		}
		e := Event{Fields: l.f, Kind: "log", Level: level, Message: message}
		e.Extra.Payload = data
		e.Extra.Phase = phase
		l.c.enqueueClean(e)
	}
	return nil
}
