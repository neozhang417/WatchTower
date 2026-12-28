package mysql

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"
	wt "watchtower.local/sdk/log"
)

func (st *Store) Write(events []wt.Event, token string, checkpoint func(*sql.Tx) error) (bool, error) {

	tx, err := st.db.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if token != "" {
		r, err := tx.Exec("INSERT IGNORE INTO batches VALUES(?,?)", token, time.Now().UnixMilli())
		if err != nil {
			return false, err
		}
		if n, _ := r.RowsAffected(); n == 0 {
			return false, nil
		}
	}
	if len(events) > 0 {
		args := make([]any, 0, 19*len(events))
		for _, e := range events {
			e.Redact()
			extra, err := json.Marshal(e.Extra)
			if err != nil {
				return false, err
			}
			args = append(args, e.Project, e.Service, e.Kind, e.At, e.Name, e.Level, e.Message, e.Trace, e.Span, e.Parent, e.User, e.Agent, e.Function, e.Resource, e.Task, e.Code, e.Value, e.Failed, string(extra))
		}
		vals := strings.TrimSuffix(strings.Repeat("(NULL,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?),", len(events)), ",")
		if _, err = tx.Exec("INSERT INTO events VALUES "+vals, args...); err != nil {
			return false, err
		}
	}
	if err := markIncidents(tx, events); err != nil {
		return false, err
	}
	if checkpoint != nil {
		if err = checkpoint(tx); err != nil {
			return false, err
		}
	}
	err = tx.Commit()
	for _, e := range events {
		if e.Kind == "log" {
			st.summaries.invalidate()
			break
		}
	}
	return err == nil, err
}

func (st *Store) Offset(path string) (ino uint64, pos, stamp int64) {
	st.db.QueryRow("SELECT inode,pos,stamp FROM offsets WHERE file=?", path).Scan(&ino, &pos, &stamp)
	return
}
func Checkpoint(path string, inode uint64, pos, stamp int64) func(*sql.Tx) error {
	return func(tx *sql.Tx) error {
		_, err := tx.Exec("REPLACE INTO offsets VALUES(?,?,?,?)", path, inode, pos, stamp)
		return err
	}
}

func (st *Store) Append(events []wt.Event, token string) (bool, error) {
	return st.Write(events, token, nil)
}
