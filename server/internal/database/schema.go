package database

import (
	"gorm.io/gorm"

	"watchtower.local/server/internal/entity"
)

// Apply creates missing tables from the entities. Existing tables only receive
// known additive changes so startup never rewrites a populated column or index.
func Apply(db *gorm.DB) error {
	m := db.Migrator()
	var missing []any
	for _, table := range []any{&entity.Event{}, &entity.AlarmRule{}, &entity.AlarmHistory{}, &entity.IncidentRef{}, &entity.Batch{}, &entity.Offset{}, &entity.Rule{}} {
		if !m.HasTable(table) {
			missing = append(missing, table)
		}
	}
	if len(missing) > 0 {
		if err := db.Set("gorm:table_options", "ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin").AutoMigrate(missing...); err != nil {
			return err
		}
	}
	for _, column := range []struct {
		table any
		field string
	}{
		{&entity.Event{}, "Extra"}, {&entity.AlarmRule{}, "Created"},
	} {
		if !m.HasColumn(column.table, column.field) {
			if err := m.AddColumn(column.table, column.field); err != nil {
				return err
			}
		}
	}
	return MigrateZTimer(db)
}

// MigrateZTimer merges old service names in WatchTower's own data.
func MigrateZTimer(db *gorm.DB) error {
	return db.Transaction(func(tx *gorm.DB) error {
		const project, oldName, newName = "ZTimer", "xtimer", "ztimer"
		const scope = "project=? AND service=?"
		// Copy first so an existing canonical rule wins on duplicate keys.
		if err := tx.Exec("INSERT IGNORE INTO rules (project,service,name,code) SELECT project,?,name,code FROM rules WHERE "+scope, newName, project, oldName).Error; err != nil {
			return err
		}
		if err := tx.Where(scope, project, oldName).Delete(&entity.Rule{}).Error; err != nil {
			return err
		}
		for _, table := range []any{&entity.AlarmRule{}, &entity.AlarmHistory{}, &entity.Event{}} {
			if err := tx.Model(table).Where(scope, project, oldName).Update("service", newName).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
