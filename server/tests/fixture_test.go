package tests

import (
	"database/sql"
	"gorm.io/gorm"
	"net/http"
	"time"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/dao"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/model"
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

type Stats = model.Stats
type Row = model.Row
type incident = service.Incident
type sceneReport = service.SceneReport
type logSummary = dto.LogSummary
