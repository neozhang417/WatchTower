package main

import (
	"net/http"
	"sort"
	"sync"
	"time"
	wt "watchtower.local/sdk/log"
)

func canonical(p, s string) string {
	if p == "ZTimer" && s == "xtimer" {
		return "ztimer"
	}
	return s
}

// Keep only known identifiers and fixed reasons. Malformed input must not
// create an unbounded collection of labels or echo arbitrary client data.
type sourceKey struct{ Project, Service, Reason string }
type receipt struct {
	sourceKey
	Batches, Last int64
}

var receipts = struct {
	sync.Mutex
	items map[sourceKey]receipt
}{items: make(map[sourceKey]receipt)}

func noteBatch(e wt.Event, reason string) {
	p, s := e.Project, e.Service
	if projects[p] == nil {
		p = ""
	}
	if !valid(p, s) {
		s = ""
	}
	k := sourceKey{p, s, reason}
	receipts.Lock()
	defer receipts.Unlock()
	x := receipts.items[k]
	x.sourceKey = k
	x.Batches++
	x.Last = time.Now().UnixMilli()
	receipts.items[k] = x
}
func reject(w http.ResponseWriter, e wt.Event, reason string, code int) {
	noteBatch(e, reason)
	http.Error(w, reason, code)
}
func diagnostics(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Query().Get("project")
	if projects[p] == nil {
		http.Error(w, "project", 400)
		return
	}
	list := []receipt{}
	receipts.Lock()
	for _, v := range receipts.items {
		if v.Project == p || v.Project == "" {
			list = append(list, v)
		}
	}
	receipts.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].Last > list[j].Last })
	reply(w, list)
}

func invalidReason(e wt.Event) string {
	switch {
	case projects[e.Project] == nil:
		return "unknown project"
	case !valid(e.Project, e.Service):
		return "unknown service"
	case e.Kind == "heartbeat" && (e.Name == "" || len(e.Name) > 128):
		return "invalid fields"
	case !allowed[e.Kind]:
		return "unknown kind"
	case e.At <= 0 || e.At > 253402300799999:
		return "invalid timestamp"
	case e.Kind == "log" && !validLevel(e.Level):
		return "invalid level"
	case !e.ValidFields():
		return "invalid fields"
	case !e.ValidAnalysis():
		return "invalid analysis"
	}
	return ""
}
