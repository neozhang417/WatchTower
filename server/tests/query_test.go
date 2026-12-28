package tests

import (
	"testing"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/collector"
)

func TestPercentiles(t *testing.T) {
	var s Stats
	for i := 100; i > 0; i-- {
		s.Add(Row{Event: wt.Event{Value: float64(i), Failed: i > 90}})
	}
	s.Add(Row{Event: wt.Event{Value: 999, Failed: true}, Ignored: true})
	s.Finish()
	if s.Count != 101 || s.Failed != 10 || s.Success != 90 || s.P95 != 95 || s.P99 != 99 || s.Ignored != 1 {
		t.Fatal(s)
	}
}
func TestParse(t *testing.T) {
	e := collector.Parse("2026-12-06T23:37:06.219+0800 ERROR user_id=12 task_id=9", "ZTimer", "xtimer", 0)
	if e.User != "12" || e.Task != "9" || e.Level != "ERROR" || e.At == 0 {
		t.Fatal(e)
	}
	if wt.Redact("token=private") != "[敏感内容已隐藏]" {
		t.Fatal("redaction")
	}
}
