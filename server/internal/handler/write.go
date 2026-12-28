package handler

import (
	"encoding/json"
	"io"
	"net/http"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/model"
	"watchtower.local/server/internal/service"
)

func (h *API) Ingest(w http.ResponseWriter, r *http.Request) {
	var es []wt.Event
	token := r.Header.Get("X-Batch")
	if len(token) > 128 {
		h.svc.NoteBatch(wt.Event{}, "invalid batch ID")
		http.Error(w, "invalid batch ID", 400)
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<20))
	if dec.Decode(&es) != nil || dec.Decode(new(any)) != io.EOF || len(es) > 512 || len(es) == 0 {
		h.svc.NoteBatch(wt.Event{}, "invalid batch")
		http.Error(w, "invalid batch", 400)
		return
	}

	respond(w, nil, h.svc.Ingest(es, token))
}
func (h *API) Rule(w http.ResponseWriter, r *http.Request) {
	var x dto.RuleChange
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&x) != nil {
		http.Error(w, "invalid rule", 400)
		return
	}
	v, err := h.svc.ChangeRules(r.Context(), x, r.Method == "DELETE")
	respond(w, v, err)
}
func (h *API) Alerts(w http.ResponseWriter, r *http.Request) {
	var x model.Alarm
	if r.Method != "GET" && json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&x) != nil {
		http.Error(w, "invalid", 400)
		return
	}
	action := map[string]service.AlarmAction{"GET": service.ListAlarms, "POST": service.CreateAlarm, "PATCH": service.MuteAlarm, "DELETE": service.DeleteAlarm}
	v, err := h.svc.Alerts(r.URL.Query().Get("project"), action[r.Method], x)
	respond(w, v, err)
}
