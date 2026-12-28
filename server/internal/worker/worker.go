package worker

import (
	"context"
	"log"
	"sync"
	"time"
	"watchtower.local/server/internal/collector"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/service"
)

func Run(ctx context.Context, c config.Config, a *service.Service) {
	var wg sync.WaitGroup
	start := func(name string, d time.Duration, fn func() error) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				if err := fn(); err != nil {
					log.Printf("%s failed: %v", name, err)
				}
				timer := time.NewTimer(d)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
		}()
	}
	start("cleanup", c.CleanupInterval, func() error { return a.Cleanup(time.Now().UnixMilli()) })
	start("alarm", c.AlertInterval, func() error { return a.Evaluate(time.Now().UnixMilli()) })
	start("resources", c.SampleInterval, collector.Sampler(c, a))
	wg.Wait()
}
