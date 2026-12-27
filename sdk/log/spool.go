package log

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"time"
)

type outcome int

const (
	delivered outcome = iota
	temporary
	permanent
)

func (c *Client) send(data []byte, token string) outcome {
	req, err := http.NewRequest("POST", c.cfg.Endpoint+"/api/ingest", bytes.NewReader(data))
	if err != nil {
		return permanent
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Batch", token)
	res, err := c.http.Do(req)
	if err != nil {
		return temporary
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	if res.StatusCode/100 == 2 {
		return delivered
	}
	if res.StatusCode/100 == 5 || res.StatusCode == 408 || res.StatusCode == 429 {
		return temporary
	}
	return permanent
}

// A single sender owns this directory. Keep the original token across retries
// and restarts. Expire before the receiver's 24-hour deduplication window.
type diskBatch struct {
	path, token string
	at, size    int64
	count       int
}
type spool struct {
	dir         string
	limit, used int64
	queue       []diskBatch
}

var batchName = regexp.MustCompile(`^([0-9]{13})-([a-f0-9]{24})-([0-9]{1,3})\.batch$`)

func openSpool(cfg Config) *spool {
	if cfg.SpoolDir == "" || cfg.Endpoint == "off" {
		return nil
	}
	scope := sha256.Sum256([]byte(cfg.Endpoint + "\x00" + cfg.Project + "\x00" + cfg.Service))
	s := &spool{dir: filepath.Join(cfg.SpoolDir, fmt.Sprintf("wt-%x", scope[:12])), limit: cfg.SpoolBytes}
	if s.limit <= 0 {
		s.limit = 64 << 20
	}
	if os.MkdirAll(s.dir, 0700) != nil {
		return nil
	}
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		m := batchName.FindStringSubmatch(entry.Name())
		if m == nil || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		at, _ := strconv.ParseInt(m[1], 10, 64)
		n, _ := strconv.Atoi(m[3])
		s.queue = append(s.queue, diskBatch{filepath.Join(s.dir, entry.Name()), m[2], at, info.Size(), n})
		s.used += info.Size()
	}
	return s
}
func (s *spool) save(data []byte, token string, count int) bool {
	if s == nil || s.used+int64(len(data)) > s.limit || len(s.queue) >= 4096 {
		return false
	}
	at := time.Now().UnixMilli()
	path := filepath.Join(s.dir, fmt.Sprintf("%013d-%s-%d.batch", at, token, count))
	f, err := os.CreateTemp(s.dir, "pending-")
	if err != nil {
		return false
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil || closeErr != nil || os.Rename(f.Name(), path) != nil {
		return false
	}
	s.used += int64(len(data))
	s.queue = append(s.queue, diskBatch{path, token, at, int64(len(data)), count})
	return true
}

// Replay at most one batch per tick, leaving room for live traffic.
func (c *Client) replay(s *spool) bool {
	if s == nil || len(s.queue) == 0 {
		return true
	}
	b := s.queue[0]
	status := permanent
	if time.Since(time.UnixMilli(b.at)) < 23*time.Hour && b.size <= 8<<20 {
		data, err := os.ReadFile(b.path)
		if err != nil && !os.IsNotExist(err) {
			return false
		}
		if json.Valid(data) {
			status = c.send(data, b.token)
		}
	}
	if status == temporary {
		return false
	}
	if err := os.Remove(b.path); err != nil && !os.IsNotExist(err) {
		return false
	}
	if status == delivered {
		c.replayOK.Add(uint64(b.count))
	} else {
		c.replayFailed.Add(uint64(b.count))
	}
	if status == permanent {
		c.dropped.Add(uint64(b.count))
	}
	c.pending.Add(-int64(b.count))
	s.used -= b.size
	s.queue = s.queue[1:]
	return true
}

// Pending returns the number of records awaiting disk replay.
func (c *Client) Pending() int64 { return c.pending.Load() }
