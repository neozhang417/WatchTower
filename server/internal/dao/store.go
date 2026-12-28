package dao

import (
	"context"

	"gorm.io/gorm"

	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/entity"
)

type Store struct {
	db        *gorm.DB
	cfg       config.Config
	summaries summaryCache
}

func New(db *gorm.DB, cfg config.Config) *Store {
	return &Store{db: db, cfg: cfg, summaries: summaryCache{data: make(map[summaryKey]dto.LogSummary), limit: cfg.CacheEntries}}
}

const businessSQL = "JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Business'))"
const statusSQL = "COALESCE(JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Status')),IF(kind IN ('in','out','agent','function'),IF(failed,IF(code='TIMEOUT' OR JSON_EXTRACT(extra,'$.Timeout')=true,'TIMEOUT','ERROR'),'SUCCESS'),''))"
const degradedSQL = "COALESCE(MAX(" + statusSQL + "='DEGRADED'),0)"
const businessErrorSQL = "COALESCE(MAX(" + businessSQL + "='ERROR'),0)"

func (st *Store) events(ctx context.Context) *gorm.DB {
	return st.db.WithContext(ctx).Model(&entity.Event{})
}

func (st *Store) Runtime() map[string]float64 {
	pool, _ := st.db.DB()
	m := wt.Runtime(pool)
	var bytes float64
	if st.db.Table("information_schema.tables").Select("COALESCE(SUM(data_length+index_length),0)").Where("table_schema=DATABASE()").Row().Scan(&bytes) == nil {
		m["Database MiB"] = bytes / 1048576
	}
	return m
}
