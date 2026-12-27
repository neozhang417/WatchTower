package log

import (
	"os"
	"time"
)

func envHeartbeat() time.Duration {
	d, _ := time.ParseDuration(os.Getenv("WATCHTOWER_HEARTBEAT"))
	return d
}

// Heartbeat marks progress in a named loop. An SDK heartbeat alone cannot
// prove that the scheduler or another business loop is making progress.
func Heartbeat(name string) {
	if c := global.Load(); c != nil {
		c.Heartbeat(name)
	}
}
func (c *Client) Heartbeat(name string) {
	if len(name) > 128 {
		c.dropped.Add(1)
		return
	}
	if name != "" {
		c.enqueue(Event{Kind: "heartbeat", Name: name})
	}
}
func (c *Client) heartbeats() {
	tick := time.NewTicker(c.cfg.HeartbeatInterval)
	defer tick.Stop()
	for {
		select {
		case <-c.stop:
			return
		case <-tick.C:
			c.Heartbeat("sdk")
		}
	}
}
