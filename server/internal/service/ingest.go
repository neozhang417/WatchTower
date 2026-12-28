package service

import (
	"log"
	"time"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/model"
)

func (a *Service) Ingest(es []wt.Event, token string) error {
	for i := range es {
		e := &es[i]
		e.Service = config.Canonical(e.Project, e.Service)
		if len(e.Extra.Payload) > 0 {
			data, err := wt.CleanPayload(e.Extra.Payload)
			if err != nil {
				a.NoteBatch(*e, "invalid payload")
				return model.Invalid("invalid payload")
			}
			e.Extra.Payload = data
		}
		e.PrepareAnalysis()
		if reason := a.invalidReason(*e); reason != "" {
			a.NoteBatch(*e, reason)
			return model.Invalid(reason)
		}
	}
	a.received.Add(uint64(len(es)))
	start := time.Now()
	committed, err := a.repo.Append(es, token)
	a.writes.observe(start)
	if committed {
		a.inserted.Add(uint64(len(es)))
	}
	if err != nil {
		a.writeFailures.Add(1)
		log.Print(err)
		a.NoteBatch(es[0], "storage unavailable")
		return model.Busy("storage unavailable")
	}
	seen := map[[2]string]bool{}
	for _, e := range es {
		key := [2]string{e.Project, e.Service}
		if !seen[key] {
			a.NoteBatch(e, "accepted")
			seen[key] = true
		}
	}
	return nil
}
