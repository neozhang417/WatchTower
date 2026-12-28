package mysql

import (
	"database/sql"
	"encoding/json"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"sync"
	"time"
	wt "watchtower.local/sdk/log"
)

// Only retain the two frequent batch shapes, never arbitrary client sizes.
// Prepare on the pool before opening a transaction, including with a pool of one.
type batchStatements struct {
	mu          sync.Mutex
	full, small *sql.Stmt
}

func insertSQL(n int) string {
	const tuple = "(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?),"
	return "INSERT INTO events(project,service,kind,at,name,level,message,trace,span,parent,user,agent,func,resource,task,code,value,failed,extra) VALUES " + strings.TrimSuffix(strings.Repeat(tuple, n), ",")
}

func (st *Store) preparedBatch(n int) (*sql.Stmt, error) {
	var slot **sql.Stmt
	switch n {
	case 256:
		slot = &st.batches.full
	case 64:
		slot = &st.batches.small
	default:
		return nil, nil
	}
	st.batches.mu.Lock()
	defer st.batches.mu.Unlock()
	if *slot == nil {
		pool, err := st.db.DB()
		if err != nil {
			return nil, err
		}
		stmt, err := pool.Prepare(insertSQL(n))
		if err != nil {
			return nil, err
		}
		*slot = stmt
	}
	return *slot, nil
}

// Close runs after HTTP requests and workers have stopped.
func (st *Store) Close() {
	for _, s := range []*sql.Stmt{st.batches.full, st.batches.small} {
		if s != nil {
			s.Close()
		}
	}
}

func insertBatch(tx *gorm.DB, stmt *sql.Stmt, n int, args []any) error {
	if conn, ok := tx.Statement.ConnPool.(gorm.Tx); ok && stmt != nil {
		ctx := tx.Statement.Context
		_, err := conn.StmtContext(ctx, stmt).ExecContext(ctx, args...)
		return err
	}
	return tx.Exec(insertSQL(n), args...).Error
}

func (st *Store) Write(events []wt.Event, token string, checkpoint func(*gorm.DB) error) (bool, error) {

	stmt, err := st.preparedBatch(len(events))
	if err != nil {
		return false, err
	}
	committed := false
	err = st.db.Transaction(func(tx *gorm.DB) error {
		if token != "" {
			result := tx.Clauses(clause.Insert{Modifier: "IGNORE"}).Create(&batch{Token: token, Ts: time.Now().UnixMilli()})
			if result.Error != nil || result.RowsAffected == 0 {
				return result.Error
			}
		}
		if len(events) > 0 {
			args := make([]any, 0, 19*len(events))
			for _, e := range events {
				e.Redact()
				extra, err := json.Marshal(e.Extra)
				if err != nil {
					return err
				}
				args = append(args, e.Project, e.Service, e.Kind, e.At, e.Name, e.Level, e.Message, e.Trace, e.Span, e.Parent, e.User, e.Agent, e.Function, e.Resource, e.Task, e.Code, e.Value, e.Failed, string(extra))
			}
			if err := insertBatch(tx, stmt, len(events), args); err != nil {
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

type batch struct {
	Token string
	Ts    int64
}

func (batch) TableName() string { return "batches" }

type offset struct {
	File       string
	Inode      uint64
	Pos, Stamp int64
}

func (offset) TableName() string { return "offsets" }

func (st *Store) Offset(path string) (uint64, int64, int64) {
	var row offset
	st.db.Where("file = ?", path).Take(&row)
	return row.Inode, row.Pos, row.Stamp
}
func Checkpoint(path string, inode uint64, pos, stamp int64) func(*gorm.DB) error {
	return func(tx *gorm.DB) error {
		return tx.Clauses(clause.OnConflict{DoUpdates: clause.AssignmentColumns([]string{"inode", "pos", "stamp"})}).Create(&offset{File: path, Inode: inode, Pos: pos, Stamp: stamp}).Error
	}
}
func (st *Store) Append(events []wt.Event, token string) (bool, error) {
	return st.Write(events, token, nil)
}
