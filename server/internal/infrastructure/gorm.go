package infrastructure

import (
	"database/sql"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"watchtower.local/server/internal/migrations"
)

// Bind GORM to the configured pool. Do not log statements containing event data.
func ORM(pool *sql.DB) (*gorm.DB, error) {
	db, err := gorm.Open(mysql.New(mysql.Config{Conn: pool, SkipInitializeWithVersion: true}), &gorm.Config{
		Logger: logger.Discard,
	})
	if err != nil {
		return nil, err
	}
	if err := migrations.Apply(db); err != nil {
		return nil, err
	}
	return db, nil
}
