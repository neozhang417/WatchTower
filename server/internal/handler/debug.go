package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/service"
)

func (d *API) Debug(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p, svc := q.Get("project"), config.Canonical(q.Get("project"), q.Get("service"))
	if d.cfg.Projects[p] == nil || (svc != "" && !d.cfg.Valid(p, svc)) {
		http.Error(w, "invalid scope", 400)
		return
	}
	var request dto.DebugGrant
	if r.Method == "POST" {
		if svc == "" || json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&request) != nil || request.Minutes < 1 || request.Minutes > 60 {
			http.Error(w, "invalid debug request", 400)
			return
		}
		for _, v := range []*string{&request.User, &request.Agent, &request.Function} {
			*v = strings.TrimSpace(*v)
			if len(*v) > 256 || wt.Redact(*v) != *v || *v == "[敏感内容已隐藏]" {
				http.Error(w, "invalid target", 400)
				return
			}
		}
		if request.User == "" && request.Agent == "" && request.Function == "" {
			http.Error(w, "missing target", 400)
			return
		}
	}

	action := map[string]service.DebugAction{"POST": service.CreateGrant, "GET": service.ListGrants, "DELETE": service.RemoveGrant}
	v, err := d.svc.Debug(p, svc, q.Get("service"), q.Get("id"), request, action[r.Method])
	respond(w, v, err)
}
