package router

import (
	"net/http"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/handler"
	"watchtower.local/server/internal/middleware"
	"watchtower.local/server/internal/service"
)

func New(c config.Config, a *service.Service) http.Handler {
	m := http.NewServeMux()
	handler.New(c, a).Bind(m)
	m.Handle("/", http.FileServer(http.Dir(c.WebDir)))
	return middleware.Local(m, a.ObserveQuery)
}
