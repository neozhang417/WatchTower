//go:build go1.21

package log

import (
	"io"
	"log/slog"
	"testing"
)

func BenchmarkSlogDisabled(b *testing.B) {
	l := slog.New(slog.NewTextHandler(io.Discard, nil))
	b.ReportAllocs()
	b.RunParallel(func(p *testing.PB) {
		for p.Next() {
			l.Debug("scheduler", "id", 3)
		}
	})
}
