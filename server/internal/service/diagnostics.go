package service

import (
	"context"
	"net/url"
	"sort"
	"sync"
	"time"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/model"
)

// Keep only known identifiers and fixed reasons. Malformed input must not
// create an unbounded collection of labels or echo arbitrary client data.
type sourceKey struct{ Project, Service, Reason string }
type receipt struct {
	sourceKey
	Batches, Last int64
}

type receiptLog struct {
	sync.Mutex
	items map[sourceKey]receipt
}

func (a *Service) NoteBatch(e wt.Event, reason string) {
	p, s := e.Project, e.Service
	if a.cfg.Projects[p] == nil {
		p = ""
	}
	if !a.cfg.Valid(p, s) {
		s = ""
	}
	k := sourceKey{p, s, reason}
	a.receipts.Lock()
	defer a.receipts.Unlock()
	x := a.receipts.items[k]
	x.sourceKey = k
	x.Batches++
	x.Last = time.Now().UnixMilli()
	a.receipts.items[k] = x
}
func (a *Service) Diagnostics(ctx context.Context, q url.Values) (any, error) {
	p := q.Get("project")
	if a.cfg.Projects[p] == nil {
		return nil, model.Invalid("project")
	}
	list := []receipt{}
	a.receipts.Lock()
	for _, v := range a.receipts.items {
		if v.Project == p || v.Project == "" {
			list = append(list, v)
		}
	}
	a.receipts.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].Last > list[j].Last })
	return list, nil
}

func (a *Service) invalidReason(e wt.Event) string {
	switch {
	case a.cfg.Projects[e.Project] == nil:
		return "unknown project"
	case !a.cfg.Valid(e.Project, e.Service):
		return "unknown service"
	case e.Kind == "heartbeat" && (e.Name == "" || len(e.Name) > 128):
		return "invalid fields"
	case !model.Allowed(e.Kind):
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
func validLevel(l string) bool {
	switch l {
	case "DEBUG", "INFO", "WARN", "ERROR":
		return true
	}
	return false
}
