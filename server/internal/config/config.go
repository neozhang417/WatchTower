package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	PageSize, GroupLimit       int
	Projects                   map[string][]string
	Port                       int
	WebDir                     string
	ReadTimeout, HeaderTimeout time.Duration

	DBHost, DBUser, DBName, Credentials string
	DBPort, PoolSize                    int

	Days, AlarmDays, SampleDays, SampleCount int
	CacheEntries, TraceRows, TraceMiB        int
	AnalysisRows, IncidentLimit, DebugRules  int

	AlertInterval, SampleInterval, CleanupInterval time.Duration
	MuteDuration, RefreshInterval                  time.Duration
}

func Defaults() Config {
	return Config{
		Projects: map[string][]string{
			"InterviewAgent": {"rag", "backend", "frontend"},
			"ZTimer":         {"ztimer"},
			"WatchTower":     {"server"},
		},
		PageSize: 80, GroupLimit: 200,
		Port: 8787, WebDir: "web/dist",
		DBHost: "127.0.0.1", DBPort: 3318, PoolSize: 16,
		DBUser: "watchtower", DBName: "watchtower", Credentials: "data/mysql.env",
		Days: 30, AlarmDays: 30, SampleDays: 30, SampleCount: 5,
		CacheEntries: 64, TraceRows: 1000, TraceMiB: 8,
		AnalysisRows: 5000, IncidentLimit: 100000, DebugRules: 128,
		AlertInterval: 15 * time.Second, SampleInterval: 5 * time.Second,
		CleanupInterval: time.Hour, ReadTimeout: 15 * time.Second, HeaderTimeout: 5 * time.Second,
		MuteDuration: 30 * time.Minute, RefreshInterval: 5 * time.Second,
	}
}

func Load() (Config, error) { return Parse(os.Getenv) }
func Parse(env func(string) string) (Config, error) {
	c := Defaults()
	for _, k := range []struct {
		name string
		dest *int
		max  int
	}{
		{"WT_PAGE_SIZE", &c.PageSize, 500}, {"WT_GROUP_LIMIT", &c.GroupLimit, 2000},
		{"WT_PORT", &c.Port, 65535}, {"WT_DB_PORT", &c.DBPort, 65535}, {"WT_DB_POOL", &c.PoolSize, 256},
		{"WT_EVENT_DAYS", &c.Days, 3650}, {"WT_ALARM_DAYS", &c.AlarmDays, 3650},
		{"WT_INCIDENT_DAYS", &c.SampleDays, 365}, {"WT_INCIDENT_SAMPLES", &c.SampleCount, 20},
		{"WT_SUMMARY_CACHE", &c.CacheEntries, 512}, {"WT_TRACE_ROWS", &c.TraceRows, 10000}, {"WT_TRACE_MIB", &c.TraceMiB, 64},
		{"WT_ANALYSIS_ROWS", &c.AnalysisRows, 50000}, {"WT_INCIDENT_LIMIT", &c.IncidentLimit, 100000}, {"WT_DEBUG_RULES", &c.DebugRules, 1024},
	} {
		if v := env(k.name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > k.max {
				return Config{}, fmt.Errorf("%s must be 1..%d", k.name, k.max)
			}
			*k.dest = n
		}
	}
	for k, d := range map[string]*time.Duration{
		"WT_REFRESH_INTERVAL": &c.RefreshInterval,
		"WT_ALERT_INTERVAL":   &c.AlertInterval,
		"WT_SAMPLE_INTERVAL":  &c.SampleInterval,
		"WT_CLEANUP_INTERVAL": &c.CleanupInterval,
		"WT_READ_TIMEOUT":     &c.ReadTimeout,
		"WT_HEADER_TIMEOUT":   &c.HeaderTimeout,
		"WT_MUTE_DURATION":    &c.MuteDuration,
	} {
		if v := env(k); v != "" {
			t, err := time.ParseDuration(v)
			if err != nil || t < time.Second || t > 24*time.Hour {
				return Config{}, fmt.Errorf("%s must be a duration from 1s to 24h", k)
			}
			*d = t
		}
	}
	for k, d := range map[string]*string{
		"WT_DB_HOST": &c.DBHost,
		"WT_DB_USER": &c.DBUser,
		"WT_DB_NAME": &c.DBName,
		"WT_DB_FILE": &c.Credentials,
		"WT_WEB_DIR": &c.WebDir,
	} {
		if v := env(k); v != "" {
			if strings.TrimSpace(v) == "" {
				return Config{}, fmt.Errorf("invalid %s", k)
			}
			*d = v
		}
	}
	if raw := env("WT_EXTRA_PROJECTS"); raw != "" {
		var extra map[string][]string
		if json.Unmarshal([]byte(raw), &extra) != nil {
			return Config{}, errors.New("invalid WT_EXTRA_PROJECTS")
		}
		for p, services := range extra {
			if c.Projects[p] != nil || strings.TrimSpace(p) != p || len(p) == 0 || len(p) > 48 || len(services) == 0 {
				return Config{}, errors.New("invalid or duplicate project")
			}
			seen := map[string]bool{}
			for _, service := range services {
				if len(service) == 0 || len(service) > 48 || service == "WSL" || seen[service] || strings.TrimSpace(service) != service {
					return Config{}, errors.New("invalid service")
				}
				seen[service] = true
			}
			c.Projects[p] = services
		}
	}

	return c, nil
}
func (c Config) Valid(p, s string) bool {
	for _, v := range c.Projects[p] {
		if v == s {
			return true
		}
	}
	return false
}

func Canonical(p, s string) string {
	if p == "ZTimer" && s == "xtimer" {
		return "ztimer"
	}
	return s
}
