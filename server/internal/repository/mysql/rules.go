package mysql

import (
	"context"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/model"
)

func (st *Store) Rules(project string) []model.Rule {
	a := []model.Rule{}
	rows, err := st.db.Query("SELECT * FROM rules WHERE project=?", project)
	if err != nil {
		return a
	}
	defer rows.Close()
	for rows.Next() {
		var x model.Rule
		if rows.Scan(&x.Project, &x.Service, &x.Name, &x.Code) == nil && st.cfg.Valid(x.Project, x.Service) {
			a = append(a, x)
		}
	}
	return a
}

func (st *Store) ChangeRules(ctx context.Context, x dto.RuleChange, remove bool) error {
	q := "INSERT IGNORE INTO rules VALUES(?,?,?,?)"
	if remove {
		q = "DELETE FROM rules WHERE project=? AND service=? AND name=? AND code=?"
	}
	tx, err := st.db.BeginTx(ctx, nil)
	if err != nil {
		return model.Busy("busy")
	}
	defer tx.Rollback()
	for _, code := range x.Codes {
		if _, err = tx.ExecContext(ctx, q, x.Project, x.Service, x.Name, code); err != nil {
			return model.Busy("busy")
		}
	}
	if tx.Commit() != nil {
		return model.Busy("busy")
	}
	return nil
}
