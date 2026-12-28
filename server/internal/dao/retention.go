package dao

import (
	"errors"
	"sort"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/entity"
)

const dayMs = int64(24 * time.Hour / time.Millisecond)

func markIncidents(tx *gorm.DB, events []wt.Event) error {
	type ref struct{ project, id, trace string }
	var keys []ref
	latest := map[ref]int64{}
	for _, e := range events {
		if !dto.Exceptional(e) || !dto.UsableTrace(e.Trace) {
			continue
		}
		e.Redact()
		if !dto.UsableTrace(e.Trace) {
			continue
		}
		k := ref{e.Project, dto.Describe(e).ID(), e.Trace}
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
	refs := make([]entity.IncidentRef, len(keys))
	for i, k := range keys {
		refs[i] = entity.IncidentRef{Project: k.project, Fingerprint: k.id, Trace: k.trace, LastSeen: latest[k]}
	}
	return tx.Clauses(clause.OnConflict{DoUpdates: clause.Assignments(map[string]any{
		"last_seen": gorm.Expr("GREATEST(last_seen, VALUES(last_seen))"),
	})}).CreateInBatches(&refs, batchSize).Error
}

const pruneSamplesSQL = `DELETE i FROM incident_refs i JOIN (
 SELECT project,fingerprint,trace,ROW_NUMBER() OVER(PARTITION BY project,fingerprint ORDER BY last_seen DESC, trace) AS pos FROM incident_refs
 ) ranked USING(project,fingerprint,trace) WHERE ranked.pos>?`

func (st *Store) ExpireEvents(now int64) error {
	defer st.summaries.invalidate()
	if err := st.db.Where("last_seen<=?", now-int64(st.cfg.SampleDays)*dayMs).Delete(&entity.IncidentRef{}).Error; err != nil {
		return err
	}
	err := st.db.Exec(pruneSamplesSQL, st.cfg.SampleCount).Error
	if err != nil {
		return err
	}
	protected := st.db.Model(&entity.IncidentRef{}).Select("1").
		Where("incident_refs.project=events.project AND incident_refs.trace=events.trace").
		Where("CAST(incident_refs.trace AS BINARY)=CAST(events.trace AS BINARY)")
	return st.db.Where("(at<? OR (at<? AND kind='log' AND level='DEBUG' AND JSON_EXTRACT(extra,'$.IncidentOnly')=true))", now-int64(st.cfg.Days)*dayMs, now-dayMs).
		Where("NOT EXISTS (?)", protected).Delete(&entity.Event{}).Error
}

func (st *Store) Cleanup(now int64) error {
	err := st.ExpireEvents(now)
	e := st.db.Where("at<?", now-int64(st.cfg.AlarmDays)*dayMs).Delete(&entity.AlarmHistory{}).Error
	b := st.db.Where("ts<?", now-dayMs).Delete(&entity.Batch{}).Error
	return errors.Join(err, e, b)
}
