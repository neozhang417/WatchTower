package service

import (
	"sort"
	"sync"
	"time"
)

type latencies struct {
	sync.Mutex
	data []float64
	next int
}

func (s *latencies) observe(start time.Time) {
	s.Lock()
	defer s.Unlock()
	ms := float64(time.Since(start)) / 1e6
	if len(s.data) < 1024 {
		s.data = append(s.data, ms)
	} else {
		s.data[s.next] = ms
		s.next = (s.next + 1) % 1024
	}
}
func (s *latencies) p99() float64 {
	s.Lock()
	data := append([]float64{}, s.data...)
	s.Unlock()
	if len(data) == 0 {
		return 0
	}
	sort.Float64s(data)
	return data[(len(data)*99-1)/100]
}
func (a *Service) RuntimeSample(previous *[2]uint64, dt float64) map[string]float64 {
	m := a.store.Runtime()
	now := [2]uint64{a.received.Load(), a.inserted.Load()}
	if dt >= 1 {
		m["Received /s"] = float64(now[0]-previous[0]) / dt
		m["Inserted /s"] = float64(now[1]-previous[1]) / dt
	}
	*previous = now
	m["Write failures"] = float64(a.writeFailures.Load())
	m["Write P99 ms"] = a.writes.p99()
	m["Query P99 ms"] = a.queries.p99()
	return m
}
