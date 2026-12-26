package main

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"time"
	wt "watchtower.local/sdk/log"
)

var ansi = regexp.MustCompile("\\x1b\\[[0-9;]*m")
var level = regexp.MustCompile(`\b(DEBUG|INFO|WARN|ERROR|FATAL|PANIC)\b`)
var kv = regexp.MustCompile(`\b(user_id|agent|function|task_id|trace_id|resource_id|error_code)=([^ ]+)`)

func parse(s, p, svc string, stamp int64) wt.Event {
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
func tail(path, p, s string) error {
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
	db.QueryRow("SELECT inode,pos,stamp FROM offsets WHERE file=?", path).Scan(&ino, &pos, &stamp)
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
			e := parse(line, p, s, stamp)
			stamp = e.At
			if stamp >= time.Now().AddDate(0, 0, -30).UnixMilli() {
				es = append(es, e)
			}
		}
		if prev == pos {
			break
		}
		if err := write(es, "", func(tx *sql.Tx) error {
			_, e := tx.Exec("REPLACE INTO offsets VALUES(?,?,?,?)", path, st.Ino, pos, stamp)
			return e
		}); err != nil {
			return err
		}
	}
	return nil
}
func collect() {
	home, _ := os.UserHomeDir()
	for {
		for p, services := range projects {
			for _, s := range services {
				path := filepath.Join(home, "ZTimer", "logs", s+".log")
				if p == "InterviewAgent" {
					path = "/tmp/interview-" + s + ".log"
				}
				if err := tail(path, p, s); err != nil {
					log.Print(err)
				}
			}
		}
		time.Sleep(2 * time.Second)
	}
}
func read(path string) string { v, _ := os.ReadFile(path); return string(v) }
func sample() {
	home, _ := os.UserHomeDir()
	prev := map[string]int64{}
	last := time.Now()
	for {
		now := time.Now()
		dt := now.Sub(last).Seconds()
		last = now
		cur := map[string]int64{}
		var es []wt.Event
		add := func(p, s, id string, mem, cpu float64) {
			for name, val := range map[string]float64{"RSS (MiB)": mem, "CPU (%)": cpu} {
				if val >= 0 {
					es = append(es, wt.Event{At: now.UnixMilli(), Kind: "resource", Project: p, Service: s, Fields: wt.Fields{Resource: id}, Name: name, Value: val})
				}
			}
		}
		files, _ := filepath.Glob("/proc/[0-9]*/exe")
		for _, f := range files {
			path, _ := os.Readlink(f)
			path = strings.TrimSuffix(path, " (deleted)")
			p, s := "ZTimer", filepath.Base(path)
			switch {
			case strings.HasPrefix(path, home+"/interview_agent/"):
				p = "InterviewAgent"
				s = "backend"
			case strings.HasPrefix(path, home+"/ZTimer/") && valid(p, s):
			case s == "node":
				cwd, _ := os.Readlink(filepath.Dir(f) + "/cwd")
				if cwd != home+"/interview-agent-web" {
					continue
				}
				p = "InterviewAgent"
				s = "frontend"
			default:
				continue
			}
			d := filepath.Dir(f)
			a := strings.Fields(read(d + "/stat"))
			if len(a) < 24 {
				continue
			}
			id := filepath.Base(d)
			key := id + "-" + a[21]
			cur[key] = num(a[13]) + num(a[14])
			cpu := -1.0
			if old, ok := prev[key]; ok {
				cpu = float64(cur[key]-old) / dt
			}
			add(p, s, id, float64(num(a[23]))*float64(os.Getpagesize())/1048576, cpu)
		}
		var total, avail int64
		for _, l := range strings.Split(read("/proc/meminfo"), "\n") {
			fmt.Sscanf(l, "MemTotal: %d", &total)
			fmt.Sscanf(l, "MemAvailable: %d", &avail)
		}
		a := strings.Fields(strings.Split(read("/proc/stat"), "\n")[0])
		if len(a) >= 9 {
			for _, v := range a[1:9] {
				cur["total"] += num(v)
			}
			cur["idle"] = num(a[4]) + num(a[5])
			cpu := -1.0
			if delta := cur["total"] - prev["total"]; prev["total"] > 0 && delta > 0 {
				cpu = 100 * (1 - float64(cur["idle"]-prev["idle"])/float64(delta))
			}
			for p := range projects {
				add(p, "WSL", "WSL", float64(total-avail)/1024, cpu)
			}
		}
		prev = cur
		if err := write(es, "", nil); err != nil {
			log.Print(err)
		}
		time.Sleep(5 * time.Second)
	}
}
