package main

import (
	"context"
	"database/sql"
	"net/url"
	"sync"
)

type logBin struct {
	At                      int64
	Count, Errors, Warnings int
}
type logSummary struct {
	Levels   map[string]int
	Methods  map[string]int
	Timeline []logBin
	Count    int
}

// Bound the number of groups even when clients supply arbitrary function names.
func summarize(ctx context.Context, tx *sql.Tx, where string, args []any, lo, hi, step int64) (logSummary, error) {
	s := logSummary{Levels: map[string]int{}, Methods: map[string]int{}}
	for at := lo; at < hi; at += step {
		s.Timeline = append(s.Timeline, logBin{At: at})
	}
	rows, err := tx.QueryContext(ctx, `SELECT (at-?) DIV ? AS bucket, level,
 CASE WHEN func IN ('BM25.Retrieve','Milvus.RetrieveByUser','Milvus.Retrieve','RRF.Retrieve') THEN func ELSE '' END AS method,
 COUNT(*) FROM events WHERE `+where+" GROUP BY bucket,level,method", append([]any{lo, step}, args...)...)
	if err != nil {
		return s, err
	}
	defer rows.Close()
	for rows.Next() {
		var i, n int
		var level, method string
		if err := rows.Scan(&i, &level, &method, &n); err != nil {
			return s, err
		}
		s.Count += n
		s.Levels[level] += n
		s.Methods[method] += n
		b := &s.Timeline[i]
		b.Count += n
		switch level {
		case "ERROR":
			b.Errors += n
		case "WARN":
			b.Warnings += n
		}
	}
	return s, rows.Err()
}

// A page or sort change can reuse the same aggregate. Only immutable results
// are stored. A commit that overlaps a read prevents publication of that read.
type summaryKey struct {
	generation uint64
	ceiling    int64
	query      string
}

var summaries = struct {
	sync.Mutex
	generation uint64
	data       map[summaryKey]logSummary
}{data: make(map[summaryKey]logSummary)}

func invalidateSummaries() {
	summaries.Lock()
	summaries.generation++
	clear(summaries.data)
	summaries.Unlock()
}

func newSummaryKey(params url.Values) summaryKey {
	summaries.Lock()
	generation := summaries.generation
	summaries.Unlock()
	for _, key := range []string{"page", "order", "ceiling", "group"} {
		params.Del(key)
	}
	return summaryKey{generation: generation, query: params.Encode()}
}

func (key summaryKey) read(ctx context.Context, tx *sql.Tx, where string, args []any, lo, hi, step int64) (logSummary, error) {
	summaries.Lock()
	s, found := summaries.data[key]
	summaries.Unlock()
	if found {
		return s, nil
	}
	s, err := summarize(ctx, tx, where, args, lo, hi, step)
	if err == nil && len(key.query) < 8192 {
		summaries.Lock()
		if key.generation == summaries.generation {
			if len(summaries.data) >= 64 {
				clear(summaries.data)
			}
			summaries.data[key] = s
		}
		summaries.Unlock()
	}
	return s, err
}
