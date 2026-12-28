package service

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/model"
)

// Temporary grants are scoped to one running instance.
type debugStore struct {
	mu    sync.Mutex
	rules []wt.DebugRule
}

type DebugAction int

const (
	ListGrants DebugAction = iota
	CreateGrant
	RemoveGrant
)

func (a *Service) Debug(p, svc, original, idToRemove string, request dto.DebugGrant, action DebugAction) ([]wt.DebugRule, error) {
	create, list, remove := action == CreateGrant, action == ListGrants, action == RemoveGrant
	now := time.Now()
	a.grants.mu.Lock()
	kept := a.grants.rules[:0]
	for _, rule := range a.grants.rules {
		if rule.Expires <= now.UnixMilli() || (remove && rule.Project == p && rule.Service == svc && rule.ID == idToRemove) {
			continue
		}
		kept = append(kept, rule)
	}
	a.grants.rules = kept
	if create {
		if len(a.grants.rules) >= a.cfg.DebugRules {
			a.grants.mu.Unlock()
			return nil, model.Limit("too many active rules")
		}
		var id [12]byte
		if _, err := rand.Read(id[:]); err != nil {
			a.grants.mu.Unlock()
			return nil, model.Busy("unavailable")
		}
		a.grants.rules = append(a.grants.rules, wt.DebugRule{ID: hex.EncodeToString(id[:]), Project: p, Service: svc, User: request.User, Agent: request.Agent, Function: request.Function, Expires: now.Add(time.Duration(request.Minutes) * time.Minute).UnixMilli()})
	}
	out := []wt.DebugRule{}
	for _, rule := range a.grants.rules {
		if rule.Project == p && (svc == "" || rule.Service == svc) {
			// Legacy clients compare the returned grant against their local config.
			if list && svc != "" {
				rule.Service = original
			}
			out = append(out, rule)
		}
	}
	a.grants.mu.Unlock()
	return out, nil
}
