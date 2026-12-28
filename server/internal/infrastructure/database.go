package infrastructure

import (
	"database/sql"
	"errors"
	"github.com/go-sql-driver/mysql"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/migrations"
)

func Open(c config.Config) (*sql.DB, error) {
	cfg := mysql.NewConfig()
	cfg.User = c.DBUser
	cfg.DBName = c.DBName
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(c.DBHost, strconv.Itoa(c.DBPort))
	cfg.Timeout = 3 * time.Second
	cfg.ReadTimeout = 20 * time.Second
	cfg.WriteTimeout = 10 * time.Second
	buf, err := os.ReadFile(c.Credentials)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(buf), "\n") {
		if strings.HasPrefix(line, "WT_DB_PASSWORD=") {
			cfg.Passwd = strings.TrimSuffix(strings.TrimPrefix(line, "WT_DB_PASSWORD="), "\r")
		}
	}
	if cfg.Passwd == "" {
		return nil, errors.New("missing MySQL configuration")
	}
	return Connect(cfg, c.PoolSize)
}
func Connect(cfg *mysql.Config, size int) (*sql.DB, error) {
	// Keep credentials and database names out of the DSN parser.
	opts := cfg.Clone()
	opts.MultiStatements = false
	opts.InterpolateParams = false
	connector, err := mysql.NewConnector(opts)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(size)
	db.SetMaxIdleConns(min(8, size))
	db.SetConnMaxLifetime(3 * time.Minute)
	if err := migrations.Apply(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
