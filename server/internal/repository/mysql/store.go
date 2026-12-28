package mysql

import (
	"database/sql"
	"encoding/json"
	"gorm.io/gorm"
	"watchtower.local/server/internal/dto"

	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/model"
)

type Store struct {
	db        *gorm.DB
	cfg       config.Config
	summaries summaryCache
	batches   batchStatements
}

func New(db *gorm.DB, cfg config.Config) *Store {
	return &Store{db: db, cfg: cfg, summaries: summaryCache{data: make(map[summaryKey]dto.LogSummary), limit: cfg.CacheEntries}}
}
func ScanEvent(rows *sql.Rows) (model.Row, error) {
	var e model.Row
	var extra []byte
	err := rows.Scan(&e.ID, &e.Project, &e.Service, &e.Kind, &e.At, &e.Name, &e.Level, &e.Message, &e.Trace, &e.Span, &e.Parent, &e.User, &e.Agent, &e.Function, &e.Resource, &e.Task, &e.Code, &e.Value, &e.Failed, &extra)
	if err == nil && len(extra) > 0 {
		err = json.Unmarshal(extra, &e.Extra)
	}
	return e, err
}

const businessSQL = "JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Business'))"
const statusSQL = "COALESCE(JSON_UNQUOTE(JSON_EXTRACT(extra,'$.Status')),IF(kind IN ('in','out','agent','function'),IF(failed,IF(code='TIMEOUT' OR JSON_EXTRACT(extra,'$.Timeout')=true,'TIMEOUT','ERROR'),'SUCCESS'),''))"
const degradedSQL = "COALESCE(MAX(" + statusSQL + "='DEGRADED'),0)"
const businessErrorSQL = "COALESCE(MAX(" + businessSQL + "='ERROR'),0)"

func (st *Store) Runtime() map[string]float64 {
	pool, _ := st.db.DB()
	m := wt.Runtime(pool)
	var bytes float64
	if st.db.Raw("SELECT COALESCE(SUM(data_length+index_length),0) FROM information_schema.tables WHERE table_schema=DATABASE()").Row().Scan(&bytes) == nil {
		m["Database MiB"] = bytes / 1048576
	}
	return m
}
