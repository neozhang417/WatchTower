package collector

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/service"
)

func num(s string) int64      { v, _ := strconv.ParseInt(s, 10, 64); return v }
func read(path string) string { v, _ := os.ReadFile(path); return string(v) }
func Sampler(cfg config.Config, svc *service.Service) func() error {
	var previous [2]uint64
	pid := fmt.Sprint(os.Getpid())
	prev := map[string]int64{}
	last := time.Now()
	return func() error {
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
		// Only this process and aggregate host counters. Never enumerate other processes.
		if stat := read("/proc/self/stat"); stat != "" {
			fields := strings.Fields(stat[strings.LastIndex(stat, ")")+1:])
			if len(fields) >= 22 {
				cur["self"] = num(fields[11]) + num(fields[12])
				cpu := -1.0
				if old, ok := prev["self"]; ok && dt > 0 {
					cpu = float64(cur["self"]-old) / dt
				}
				add("WatchTower", "server", pid, float64(num(fields[21]))*float64(os.Getpagesize())/1048576, cpu)
			}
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
			for p := range cfg.Projects {
				add(p, "WSL", "WSL", float64(total-avail)/1024, cpu)
			}
		}
		for name, value := range svc.RuntimeSample(&previous, dt) {
			es = append(es, wt.Event{Project: "WatchTower", Service: "server", Kind: "resource", At: now.UnixMilli(), Name: name, Value: value, Fields: wt.Fields{Resource: pid}})
		}
		prev = cur
		return svc.Record(es)
	}
}
