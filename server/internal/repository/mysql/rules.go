package mysql

import (
	"context"
	"gorm.io/gorm/clause"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/model"
)

type rule model.Rule

func (rule) TableName() string { return "rules" }

func (st *Store) Rules(project string) []model.Rule {
	var rows []rule
	if err := st.db.Where("project = ?", project).Find(&rows).Error; err != nil {
		return []model.Rule{}
	}
	list := make([]model.Rule, 0, len(rows))
	for _, x := range rows {
		if st.cfg.Valid(x.Project, x.Service) {
			list = append(list, model.Rule(x))
		}
	}
	return list
}
func (st *Store) ChangeRules(ctx context.Context, x dto.RuleChange, remove bool) error {
	if len(x.Codes) == 0 {
		return model.Invalid("empty codes")
	}
	db := st.db.WithContext(ctx)
	var err error
	if remove {
		err = db.Where("project = ? AND service = ? AND name = ? AND code IN ?", x.Project, x.Service, x.Name, x.Codes).Delete(&rule{}).Error
	} else {
		rows := make([]rule, len(x.Codes))
		for i, code := range x.Codes {
			rows[i] = rule{Project: x.Project, Service: x.Service, Name: x.Name, Code: code}
		}
		err = db.Clauses(clause.Insert{Modifier: "IGNORE"}).Create(&rows).Error
	}
	if err != nil {
		return model.Busy("busy")
	}
	return nil
}
