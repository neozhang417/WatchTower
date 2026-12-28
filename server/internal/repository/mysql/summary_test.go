package mysql

import (
	"net/url"
	"reflect"
	"testing"
)

func TestSummaryKeyPreservesPage(t *testing.T) {
	var cache summaryCache
	q := url.Values{"page": {"2"}, "order": {"asc"}, "group": {"level"}, "ceiling": {"42"}, "kind": {"log"}}
	key := cache.newKey(q)
	if key.query != "kind=log" || len(q) != 5 || q.Get("page") != "2" {
		t.Fatal(key, q)
	}
	cache.invalidate()
	if reflect.DeepEqual(key, cache.newKey(q)) {
		t.Fatal("reused invalidated summary")
	}
}
