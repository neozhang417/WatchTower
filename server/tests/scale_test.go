package tests

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestMillionLogs(t *testing.T) {
	if os.Getenv("WT_MILLION") != "1" {
		t.Skip()
	}
	isolatedStore(t)
	// Temporary tables are connection-local. Pin the fixture generator.
	conn, err := db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err = conn.ExecContext(context.Background(), "CREATE TEMPORARY TABLE seq(n INT PRIMARY KEY)"); err != nil {
		t.Fatal(err)
	}
	if _, err = conn.ExecContext(context.Background(), "INSERT INTO seq WITH RECURSIVE nums AS (SELECT 0 AS n UNION ALL SELECT n+1 FROM nums WHERE n<999) SELECT n FROM nums"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 1000; i++ {
		_, err = conn.ExecContext(context.Background(), `INSERT INTO events SELECT NULL,'InterviewAgent','rag','log',?+n,'','INFO','fixture','','','','','','BM25.Retrieve','','','',0,0,NULL FROM seq`, 1000*i+1)
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, page := range []string{"page=0", "page=12499", "page=12499&order=asc"} {
		start := time.Now()
		d := logs(t, 1, 1000001, page)
		t.Log(page, time.Since(start))
		if d.Total.Count != 1000000 || len(d.Rows) != 80 {
			t.Fatal(d.Total)
		}
		want := int64(1000000)
		if page == "page=12499" {
			want = 80
		} else if page != "page=0" {
			want = 999921
		}
		if d.Rows[0].At != want {
			t.Fatal(d.Rows[0])
		}
	}
}
