package service

import (
	"context"
	"net/url"
	"sync"
	"sync/atomic"
	"time"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/repository"
)

type Service struct {
	grants                            debugStore
	cfg                               config.Config
	repo                              repository.Store
	received, inserted, writeFailures atomic.Uint64
	writes, queries                   latencies
	receipts                          receiptLog
	alarmLock                         sync.Mutex
}

func New(cfg config.Config, repo repository.Store) *Service {
	return &Service{cfg: cfg, repo: repo, receipts: receiptLog{items: make(map[sourceKey]receipt)}}
}
func (a *Service) ObserveQuery(t time.Time) { a.queries.observe(t) }
func (a *Service) Cleanup(now int64) error  { return a.repo.Cleanup(now) }
func (a *Service) Record(es []wt.Event) error {
	defer a.writes.observe(time.Now())
	_, err := a.repo.Append(es, "")
	return err
}
func (a *Service) Surrounding(ctx context.Context, q url.Values) (any, error) {
	return a.repo.Surrounding(ctx, q)
}
func (a *Service) Analysis(ctx context.Context, q url.Values) (any, error) {
	return a.repo.Analysis(ctx, q)
}
func (a *Service) Traces(ctx context.Context, q url.Values) (any, error) {
	return a.repo.Traces(ctx, q)
}
