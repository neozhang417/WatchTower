package handler

import (
	"net/http"
)

type download struct {
	w       http.ResponseWriter
	started bool
}

func (d *download) Write(b []byte) (int, error) {
	if !d.started {
		d.w.Header().Set("Content-Type", "application/json; charset=utf-8")
		d.w.Header().Set("Content-Disposition", "attachment; filename=\"watchtower-scene.json\"")
		d.started = true
	}
	return d.w.Write(b)
}
func (h *API) Scene(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	d := &download{w: w}
	v, err := h.svc.Scene(r.Context(), q.Get("project"), q.Get("trace"), q.Get("download") == "1", d)
	if !d.started {
		respond(w, v, err)
	}
}
