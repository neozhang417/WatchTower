package dto

import (
	"watchtower.local/server/internal/entity"
)

type RuleChange struct {
	entity.Rule
	Codes []string
}
