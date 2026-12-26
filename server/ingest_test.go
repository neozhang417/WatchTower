package main

import (
	"context"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
	wt "watchtower.local/sdk/log"
)

// TestMySQLBurst uses temporary tables bound to one connection.
// A unique service name is deliberately avoided so validation matches production.
func TestMySQLBurst(t *testing.T) {
	if os.Getenv("WT_INTEGRATION") != "1" {
		t.Skip("local MySQL integration")
	}
	if err := os.Chdir(".."); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir("server")
	if err := setup(); err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, tbl := range []string{"events", "batches"} {
		var name, ddl string
		if err := db.QueryRow("SHOW CREATE TABLE "+tbl).Scan(&name, &ddl); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(strings.Replace(ddl, "CREATE TABLE", "CREATE TEMPORARY TABLE", 1)); err != nil {
			t.Fatal(err)
		}
	}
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
	var received int
	if err := db.QueryRow("SELECT COUNT(*) FROM events").Scan(&received); err != nil {
		t.Fatal(err)
	}
	t.Logf("mysql received=%d elapsed=%s dropped=%d", received, time.Since(start), c.Dropped())
	if received != 32000 || c.Dropped() != 0 {
		t.Fail()
	}
}
