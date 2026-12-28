package tests

import (
	"context"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
	wt "watchtower.local/sdk/log"
)

func TestMySQLBurst(t *testing.T) {
	isolatedStore(t)
	srv := httptest.NewServer(routes())
	defer srv.Close()
	c := wt.New(wt.Config{Endpoint: srv.URL, Project: "InterviewAgent", Service: "rag"})
	logger := c.FromContext(context.Background())
	var wg sync.WaitGroup
	start := time.Now()
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			for j := 0; j < 2000; j++ {
				logger.Infof("load test %d %d", n, j)
			}
		}(i)
	}
	wg.Wait()
	c.Close()
	var received, distinct int
	if err := db.QueryRow("SELECT COUNT(*),COUNT(DISTINCT message) FROM events").Scan(&received, &distinct); err != nil {
		t.Fatal(err)
	}
	t.Logf("mysql received=%d elapsed=%s dropped=%d", received, time.Since(start), c.Dropped())
	if distinct != 32000 || received != 32000 || c.Dropped() != 0 {
		t.Fail()
	}
}
