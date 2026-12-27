package main

import (
	"database/sql"
	"errors"
	"github.com/go-sql-driver/mysql"
	"os"
	"strings"
	"time"
)

func setup() error {
	cfg := mysql.NewConfig()
	cfg.User = "watchtower"
	cfg.DBName = "watchtower"
	cfg.Net = "tcp"
	cfg.Addr = "127.0.0.1:3318"
	cfg.Timeout = 3 * time.Second
	cfg.ReadTimeout = 20 * time.Second
	cfg.WriteTimeout = 10 * time.Second
	cfg.InterpolateParams = true
	buf, err := os.ReadFile("data/mysql.env")
	if err != nil {
		return err
	}
	for _, line := range strings.Split(string(buf), "\n") {
		if strings.HasPrefix(line, "WT_DB_PASSWORD=") {
			cfg.Passwd = strings.TrimPrefix(line, "WT_DB_PASSWORD=")
		}
	}
	if cfg.Passwd == "" {
		return errors.New("missing MySQL configuration")
	}
	return openStore(cfg)
}

func openStore(cfg *mysql.Config) error {
	invalidateSummaries()
	var err error
	db, err = sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(16)
	db.SetMaxIdleConns(8)
	db.SetConnMaxLifetime(3 * time.Minute)
	for _, s := range []string{
		`events(id BIGINT PRIMARY KEY AUTO_INCREMENT,project VARCHAR(48),service VARCHAR(48),kind VARCHAR(24),at BIGINT,name TEXT,level VARCHAR(24),message MEDIUMTEXT,trace VARCHAR(255),span VARCHAR(255),parent VARCHAR(255),user TEXT,agent TEXT,func TEXT,resource TEXT,task TEXT,code TEXT,value DOUBLE,failed BOOLEAN,extra JSON,
 INDEX bytime(project,kind,at DESC,id DESC), INDEX bytrace(project,trace), INDEX byservice(project,kind,service,at DESC,id DESC), INDEX bylevel(project,kind,level,at DESC,id DESC), INDEX expiry(at))`,
		"alarm_rules(id BIGINT AUTO_INCREMENT PRIMARY KEY,project VARCHAR(48),service VARCHAR(48),indicator VARCHAR(32),keyword VARCHAR(128),threshold DOUBLE,minutes_window INT,active BOOLEAN DEFAULT 0,muted BIGINT DEFAULT 0,changed BIGINT DEFAULT 0,observed_value DOUBLE NULL)",
		"alarm_history(id BIGINT AUTO_INCREMENT PRIMARY KEY,project VARCHAR(48),rule_id BIGINT,service VARCHAR(48),indicator VARCHAR(32),keyword VARCHAR(128),state VARCHAR(12),value DOUBLE,at BIGINT, INDEX history(project,id))",
		"batches(token VARCHAR(128) PRIMARY KEY,ts BIGINT,INDEX(ts))",
		"offsets(file VARCHAR(512) PRIMARY KEY,inode BIGINT UNSIGNED,pos BIGINT,stamp BIGINT)",
		"rules(project VARCHAR(48),service VARCHAR(48),name VARCHAR(384),code VARCHAR(128), PRIMARY KEY(project,service,name,code))",
	} {
		if _, err := db.Exec("CREATE TABLE IF NOT EXISTS " + s + " ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin"); err != nil {
			return err
		}
	}
	return ensureExtraColumn()
}
func ensureExtraColumn() error {
	var err error
	var n int
	if err := db.QueryRow("SELECT COUNT(*) FROM information_schema.columns WHERE table_schema=DATABASE() AND table_name='events' AND column_name='extra'").Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		_, err = db.Exec("ALTER TABLE events ADD COLUMN extra JSON")
	}
	return err
}
