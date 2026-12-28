package collector

import (
	"bufio"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
	"syscall"
	"time"
	wt "watchtower.local/sdk/log"
	store "watchtower.local/server/internal/repository/mysql"
)

var ansi = regexp.MustCompile("\\x1b\\[[0-9;]*m")
var level = regexp.MustCompile(`\b(DEBUG|INFO|WARN|ERROR|FATAL|PANIC)\b`)
var kv = regexp.MustCompile(`\b(user_id|agent|function|task_id|trace_id|resource_id|error_code)=([^ ]+)`)

func Parse(s, p, svc string, stamp int64) wt.Event {
	s = strings.TrimSpace(ansi.ReplaceAllString(s, ""))
	e := wt.Event{Kind: "log", Project: p, Service: svc, Level: "INFO", At: stamp, Message: s}
	if strings.HasPrefix(s, "{") {
		var obj map[string]any
		if json.Unmarshal([]byte(s), &obj) == nil {
			if v, ok := obj["time"].(string); ok {
				if t, err := time.Parse(time.RFC3339Nano, v); err == nil {
					e.At = t.UnixMilli()
				}
			}
			if v, ok := obj["level"].(string); ok {
				e.Level = v
			}
			e.Trace, _ = obj["trace_id"].(string)
			e.User, _ = obj["user_id"].(string)
			return e
		}
	}
	parts := strings.Fields(strings.TrimPrefix(s, "time="))
	if len(parts) > 0 {
		for _, layout := range []string{"2006-01-02T15:04:05.999999999-0700", time.RFC3339Nano} {
			if t, err := time.Parse(layout, parts[0]); err == nil {
				e.At = t.UnixMilli()
				break
			}
		}
	}
	if len(s) >= 19 && s[4] == '/' {
		if t, err := time.ParseInLocation("2006/01/02 15:04:05", s[:19], time.Local); err == nil {
			e.At = t.UnixMilli()
		}
	}
	if l := level.FindString(s); l != "" {
		e.Level = l
		if l == "FATAL" || l == "PANIC" {
			e.Level = "ERROR"
		}
	}
	for _, m := range kv.FindAllStringSubmatch(s, -1) {
		v := strings.Trim(m[2], "\"")
		switch m[1] {
		case "user_id":
			e.User = v
		case "agent":
			e.Agent = v
		case "function":
			e.Function = v
		case "task_id":
			e.Task = v
		case "trace_id":
			e.Trace = v
		case "error_code":
			e.Code = v
		case "resource_id":
			e.Resource = v
		}
	}
	return e
}
func Tail(repo *store.Store, days int, path, p, s string) error {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil
	}
	st := info.Sys().(*syscall.Stat_t)
	if st.Uid != uint32(os.Getuid()) {
		return nil
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	var ino uint64
	var pos, stamp int64
	ino, pos, stamp = repo.Offset(path)
	if ino != st.Ino || pos > info.Size() {
		pos = 0
		stamp = 0
	}
	if pos == info.Size() {
		return nil
	}
	f.Seek(pos, 0)
	rd := bufio.NewReaderSize(f, 65536)
	if stamp == 0 {
		stamp = info.ModTime().UnixMilli()
	}
	for pos < info.Size() {
		es := make([]wt.Event, 0, 1000)
		prev := pos
		for len(es) < 1000 && pos < info.Size() {
			b, err := rd.ReadSlice('\n')
			if err == io.EOF {
				break
			}
			if err != nil && err != bufio.ErrBufferFull {
				return err
			}
			pos += int64(len(b))
			line := string(b)
			if strings.Contains(line, "[watchtower]") || strings.TrimSpace(line) == "" {
				continue
			}
			e := Parse(line, p, s, stamp)
			stamp = e.At
			if stamp >= time.Now().AddDate(0, 0, -days).UnixMilli() {
				es = append(es, e)
			}
		}
		if prev == pos {
			break
		}
		if _, err := repo.Write(es, "", store.Checkpoint(path, st.Ino, pos, stamp)); err != nil {
			return err
		}
	}
	return nil
}
