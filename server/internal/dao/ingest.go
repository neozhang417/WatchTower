package dao

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/entity"
)

const batchSize = 256

func (st *Store) Write(events []wt.Event, token string, checkpoint func(*gorm.DB) error) (bool, error) {
	committed := false
	err := st.db.Transaction(func(tx *gorm.DB) error {
		if token != "" {
			result := tx.Clauses(clause.Insert{Modifier: "IGNORE"}).Create(&entity.Batch{Token: token, Ts: time.Now().UnixMilli()})
			if result.Error != nil || result.RowsAffected == 0 {
				return result.Error
			}
		}
		if len(events) > 0 {
			records := make([]entity.Event, len(events))
			for i, e := range events {
				row, err := eventRecord(e)
				if err != nil {
					return err
				}
				records[i] = row
			}
			if err := tx.CreateInBatches(&records, batchSize).Error; err != nil {
				return err
			}
		}
		if err := markIncidents(tx, events); err != nil {
			return err
		}
		if checkpoint != nil {
			if err := checkpoint(tx); err != nil {
				return err
			}
		}
		committed = true
		return nil
	})
	if err != nil || !committed {
		return false, err
	}
	for _, e := range events {
		if e.Kind == "log" {
			st.summaries.invalidate()
			break
		}
	}
	return true, nil
}

func (st *Store) Offset(path string) (uint64, int64, int64) {
	var row entity.Offset
	st.db.Where("file = ?", path).Take(&row)
	return row.Inode, row.Pos, row.Stamp
}

func Checkpoint(path string, inode uint64, pos, stamp int64) func(*gorm.DB) error {
	return func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{DoUpdates: clause.AssignmentColumns([]string{"inode", "pos", "stamp"})}).Create(&entity.Offset{File: path, Inode: inode, Pos: pos, Stamp: stamp}).Error
	}
}

func (st *Store) Append(events []wt.Event, token string) (bool, error) {
	return st.Write(events, token, nil)
}
