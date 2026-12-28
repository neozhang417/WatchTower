package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/model"
	"watchtower.local/server/internal/service"
)

type API struct {
	cfg config.Config
	svc *service.Service
}

func New(cfg config.Config, a *service.Service) *API {
	return &API{cfg: cfg, svc: a}
}
func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func respond(w http.ResponseWriter, v any, err error) {
	if err != nil {
		code := 500
		switch err.(type) {
		case model.Limit:
			code = 429
		case model.Invalid:
			code = 400
		case model.Missing:
			code = 404
		case model.Busy:
			code = 503
		}
		http.Error(w, err.Error(), code)
		return
	}
	if v == nil {
		w.WriteHeader(204)
		return
	}
	reply(w, v)
}
func read(fn func(context.Context, url.Values) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := fn(r.Context(), r.URL.Query())
		respond(w, v, err)
	}
}
func (h *API) Bind(m *http.ServeMux) {
	m.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		// Only publish presentation settings. Never serialize the server configuration.
		reply(w, map[string]int64{
			"refreshMs":     h.cfg.RefreshInterval.Milliseconds(),
			"alertMs":       h.cfg.AlertInterval.Milliseconds(),
			"muteMs":        h.cfg.MuteDuration.Milliseconds(),
			"incidentLimit": int64(h.cfg.IncidentLimit),
		})
	})
	m.HandleFunc("GET /api/services", func(w http.ResponseWriter, r *http.Request) {
		services, ok := h.cfg.Projects[r.URL.Query().Get("project")]
		if !ok {
			http.Error(w, "unknown project", 400)
			return
		}
		reply(w, services)
	})

	for _, method := range []string{"GET", "POST", "DELETE"} {
		m.HandleFunc(method+" /api/debug", h.Debug)
	}
	for _, method := range []string{"GET", "POST", "PATCH", "DELETE"} {
		m.HandleFunc(method+" /api/alerts", h.Alerts)
	}
	m.HandleFunc("GET /api/scene", h.Scene)
	m.HandleFunc("GET /api/incidents", read(h.svc.Incidents))
	m.HandleFunc("GET /api/diagnostics", read(h.svc.Diagnostics))
	m.HandleFunc("GET /api/analysis", read(h.svc.Analysis))
	m.HandleFunc("GET /api/traces", read(h.svc.Traces))
	m.HandleFunc("GET /api/context", read(h.svc.Surrounding))
	m.HandleFunc("GET /api/projects", func(w http.ResponseWriter, r *http.Request) {
		names := make([]string, 0, len(h.cfg.Projects))
		for p := range h.cfg.Projects {
			names = append(names, p)
		}
		sort.Strings(names)
		reply(w, names)
	})
	m.HandleFunc("POST /api/ingest", h.Ingest)
	m.HandleFunc("POST /api/rules", h.Rule)
	m.HandleFunc("DELETE /api/rules", h.Rule)

	m.HandleFunc("GET /api/query", read(h.svc.Query))
}
