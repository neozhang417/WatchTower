package tests

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/router"
	"watchtower.local/server/internal/service"
)

func TestSettingsArePublicAndIsolated(t *testing.T) {
	for _, period := range []time.Duration{3 * time.Second, 7 * time.Second} {
		c := config.Defaults()
		c.RefreshInterval = period
		h := router.New(c, service.New(c, nil))
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest("GET", "http://localhost:8788/api/settings", nil))
		var values map[string]int64
		if json.Unmarshal(r.Body.Bytes(), &values) != nil || len(values) != 4 || values["refreshMs"] != period.Milliseconds() || values["alertMs"] != 15000 || values["muteMs"] != 1800000 || values["incidentLimit"] != 100000 {
			t.Fatal(r.Body)
		}
	}
}

func TestConfiguredPages(t *testing.T) {
	isolatedStore(t)
	c := config.Defaults()
	c.PageSize = 3
	c.TraceRows = 4
	c.IncidentLimit = 2
	configure(c)
	var batch []wt.Event
	for i := 0; i < 35; i++ {
		e := event(1000+int64(i), strconv.Itoa(i))
		e.Level = "ERROR"
		batch = append(batch, e)
	}
	send(t, batch, "custom-page", 204)
	for _, order := range []string{"asc", "desc"} {
		for _, page := range []int{0, 1, 10, 11} {
			x := logs(t, 1, 2000, "order="+order+"&page="+strconv.Itoa(page))
			if len(x.Rows) != min(3, 35-3*page) || x.Total.Count != 35 {
				t.Fatal(page, x)
			}
			for i, r := range x.Rows {
				want := 3*page + i
				if order == "desc" {
					want = 34 - want
				}
				if r.Message != strconv.Itoa(want) {
					t.Fatal(page, r.Message, want)
				}
			}
		}
	}
	for path, want := range map[string]int{"scene?project=InterviewAgent&trace=standalone": 4, "incidents?project=InterviewAgent&from=1&to=2000": 1} {
		var result struct {
			Truncated bool
			Rows      []json.RawMessage
		}
		raw := apiCall(t, "GET", path, "", 200)
		if json.Unmarshal([]byte(raw), &result) != nil || !result.Truncated || len(result.Rows) != want {
			t.Fatal(raw)
		}
	}
}
