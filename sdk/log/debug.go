package log

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"time"
)

type DebugRule struct {
	ID, Project, Service, User, Agent, Function string
	Expires                                     int64
}

func (l Logger) enabled(level string) (bool, bool) {
	if l.c == nil {
		return false, false
	}
	r := rank(level)
	remote := r >= l.c.remoteRank
	if !remote && level == "DEBUG" && l.c.remoteRank < 9 {
		remote = l.c.matches(l.f) || l.f.tail.active()
	}
	return remote && l.c.cfg.Endpoint != "off", r >= l.c.localRank
}

// DebugEnabled lets callers skip building expensive snapshots.
func (l Logger) DebugEnabled() bool { remote, local := l.enabled("DEBUG"); return remote || local }

func (c *Client) refreshDebug(ctx context.Context) {
	q := url.Values{"project": {c.cfg.Project}, "service": {c.cfg.Service}}
	req, err := http.NewRequestWithContext(ctx, "GET", c.cfg.Endpoint+"/api/debug?"+q.Encode(), nil)
	if err != nil {
		return
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return
	}
	var rules []DebugRule
	if json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&rules) == nil {
		if len(rules) == 0 {
			c.debug.Store(nil)
		} else {
			// A disconnected client must not retain a revoked grant for its full TTL.
			lease := time.Now().Add(9 * time.Second).UnixMilli()
			for i := range rules {
				if rules[i].Expires > lease {
					rules[i].Expires = lease
				}
			}
			c.debug.Store(&rules)
		}
	}
}
func (c *Client) pollDebug() {
	tick := time.NewTicker(3 * time.Second)
	defer tick.Stop()
	for {
		c.refreshDebug(context.Background())
		select {
		case <-c.stop:
			return
		case <-tick.C:
		}
	}
}

func (c *Client) matches(f Fields) bool {
	if rules := c.debug.Load(); rules != nil {
		now := time.Now().UnixMilli()
		for _, rule := range *rules {
			if rule.Project == c.cfg.Project && rule.Service == c.cfg.Service && rule.Expires > now &&
				(rule.User != "" || rule.Agent != "" || rule.Function != "") &&
				(rule.User == "" || rule.User == f.User) && (rule.Agent == "" || rule.Agent == f.Agent) && (rule.Function == "" || rule.Function == f.Function) {
				return true
			}
		}
	}
	return false
}
