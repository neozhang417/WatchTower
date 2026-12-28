package mysql

import (
	"context"
	"gorm.io/gorm"
	"maps"
	"net/url"
	"sync"
	"watchtower.local/server/internal/dto"
)

// Bound the number of groups even when clients supply arbitrary function names.
func summarize(ctx context.Context, tx *gorm.DB, where string, args []any, lo, hi, step int64) (dto.LogSummary, error) {
	s := dto.LogSummary{Levels: map[string]int{}, Methods: map[string]int{}}
	for at := lo; at < hi; at += step {
		s.Timeline = append(s.Timeline, dto.LogBin{At: at})
	}
	rows, err := tx.WithContext(ctx).Raw(`SELECT (at-?) DIV ? AS bucket, level,
 CASE WHEN func IN ('BM25.Retrieve','Milvus.RetrieveByUser','Milvus.Retrieve','RRF.Retrieve') THEN func ELSE '' END AS method,
 COUNT(*) FROM events WHERE `+where+" GROUP BY bucket,level,method", append([]any{lo, step}, args...)...).Rows()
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

type summaryCache struct {
	limit int
	sync.Mutex
	generation uint64
	data       map[summaryKey]dto.LogSummary
}

func (summaries *summaryCache) invalidate() {
	summaries.Lock()
	summaries.generation++
	clear(summaries.data)
	summaries.Unlock()
}

func (summaries *summaryCache) newKey(params url.Values) summaryKey {
	params = maps.Clone(params)
	summaries.Lock()
	generation := summaries.generation
	summaries.Unlock()
	for _, key := range []string{"page", "order", "ceiling", "group"} {
		params.Del(key)
	}
	return summaryKey{generation: generation, query: params.Encode()}
}

func (summaries *summaryCache) read(key summaryKey, ctx context.Context, tx *gorm.DB, where string, args []any, lo, hi, step int64) (dto.LogSummary, error) {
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
			if len(summaries.data) >= summaries.limit {
				clear(summaries.data)
			}
			summaries.data[key] = s
		}
		summaries.Unlock()
	}
	return s, err
}
