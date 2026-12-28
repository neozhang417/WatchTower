package mysql

import (
	"errors"
	"gorm.io/gorm"
	"sort"
	"strings"
	"time"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/model"
)

const dayMs = int64(24 * time.Hour / time.Millisecond)

func markIncidents(tx *gorm.DB, events []wt.Event) error {
	type ref struct{ project, id, trace string }
	var keys []ref
	latest := map[ref]int64{}
	for _, e := range events {
		if !model.Exceptional(e) || !model.UsableTrace(e.Trace) {
			continue
		}
		e.Redact()
		if !model.UsableTrace(e.Trace) {
			continue
		}
		k := ref{e.Project, model.Describe(e).ID(), e.Trace}
		if latest[k] == 0 {
			keys = append(keys, k)
		}
		latest[k] = max(latest[k], e.At)
	}
	if len(keys) == 0 {
		return nil
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.project != b.project {
			return a.project < b.project
		}
		if a.id != b.id {
			return a.id < b.id
		}
		return a.trace < b.trace
	})
	args := []any{}
	for _, k := range keys {
		args = append(args, k.project, k.id, k.trace, latest[k])
	}
	values := strings.TrimSuffix(strings.Repeat("(?,?,?,?),", len(keys)), ",")
	err := tx.Exec("INSERT INTO incident_refs(project,fingerprint,trace,last_seen) VALUES "+values+" AS incoming ON DUPLICATE KEY UPDATE last_seen=GREATEST(incident_refs.last_seen,incoming.last_seen)", args...).Error
	return err
}
func (st *Store) ExpireEvents(now int64) error {
	defer st.summaries.invalidate()
	if err := st.db.Exec("DELETE FROM incident_refs WHERE last_seen<=?", now-int64(st.cfg.SampleDays)*dayMs).Error; err != nil {
		return err
	}
	err := st.db.Exec(`DELETE i FROM incident_refs i JOIN (
 SELECT project,fingerprint,trace,ROW_NUMBER() OVER(PARTITION BY project,fingerprint ORDER BY last_seen DESC, trace) AS pos FROM incident_refs
 ) ranked USING(project,fingerprint,trace) WHERE ranked.pos>?`, st.cfg.SampleCount).Error
	if err != nil {
		return err
	}
	err = st.db.Exec(`DELETE FROM events WHERE
 (at<? OR (at<? AND kind='log' AND level='DEBUG' AND JSON_EXTRACT(extra,'$.IncidentOnly')=true))
 AND NOT EXISTS (SELECT 1 FROM incident_refs i WHERE i.project=events.project AND i.trace=events.trace AND CAST(i.trace AS BINARY)=CAST(events.trace AS BINARY))`, now-int64(st.cfg.Days)*dayMs, now-dayMs).Error
	return err
}

func (st *Store) Cleanup(now int64) error {
	err := st.ExpireEvents(now)
	e := st.db.Exec("DELETE FROM alarm_history WHERE at<?", now-int64(st.cfg.AlarmDays)*dayMs).Error
	b := st.db.Exec("DELETE FROM batches WHERE ts<?", now-dayMs).Error
	return errors.Join(err, e, b)
}
