package config

import (
	"testing"
	"time"
)

func TestOverrides(t *testing.T) {
	env := map[string]string{"WT_EXTRA_PROJECTS": `{"Test":["worker"]}`, "WT_PORT": "9876", "WT_PAGE_SIZE": "7", "WT_SAMPLE_INTERVAL": "2s", "WT_REFRESH_INTERVAL": "12s"}
	c, err := Parse(func(k string) string { return env[k] })
	if err != nil || !c.Valid("Test", "worker") || c.Port != 9876 || c.PageSize != 7 || c.SampleInterval != 2*time.Second || c.RefreshInterval != 12*time.Second {
		t.Fatal(c, err)
	}
	if d := Defaults(); d.Port != 8787 || d.Valid("Test", "worker") || d.PageSize != 80 || !d.Valid("ZTimer", "ztimer") {
		t.Fatal(d)
	}
}
func TestInvalidConfiguration(t *testing.T) {
	for k, v := range map[string]string{"WT_EXTRA_PROJECTS": `{"Bad":["a","a"]}`, "WT_DB_POOL": "0", "WT_PAGE_SIZE": "501", "WT_PORT": "65536", "WT_CLEANUP_INTERVAL": "0s", "WT_ALERT_INTERVAL": "no", "WT_TRACE_MIB": "-1", "WT_DB_FILE": " ", "WT_INCIDENT_SAMPLES": "21"} {
		if _, err := Parse(func(name string) string {
			if name == k {
				return v
			}
			return ""
		}); err == nil {
			t.Errorf("accepted %s", k)
		}
	}
}
