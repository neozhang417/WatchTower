package tests

import (
	"database/sql"
	"net/http"
	"time"

	"gorm.io/gorm"

	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/dao"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/router"
	"watchtower.local/server/internal/service"
)

var db *sql.DB
var orm *gorm.DB
var cfg = config.Defaults()
var repo = dao.New(nil, cfg)
var svc = service.New(cfg, repo)

func configure(c config.Config) {
	cfg = c
	repo = dao.New(orm, c)
	svc = service.New(c, repo)
}
func routes() http.Handler { return router.New(cfg, svc) }

const dayMs = int64(24 * time.Hour / time.Millisecond)

type Stats = service.Stats
type Row = dto.Row
type incident = service.Incident
type sceneReport = service.SceneReport
type logSummary = dto.LogSummary
