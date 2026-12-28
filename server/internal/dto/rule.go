package dto

import (
	"watchtower.local/server/internal/model"
)

type RuleChange struct {
	model.Rule
	Codes []string
}
