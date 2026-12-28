package service

import (
	"context"
	"strings"
	"unicode/utf8"

	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/dto"
)

func (a *Service) ChangeRules(ctx context.Context, x dto.RuleChange, remove bool) (any, error) {
	x.Service = config.Canonical(x.Project, x.Service)
	if !a.cfg.Valid(x.Project, x.Service) || x.Name == "" || utf8.RuneCountInString(x.Name) > 384 || wt.Redact(x.Name) != x.Name {
		return nil, dto.Invalid("invalid rule")
	}
	if len(x.Codes) == 0 {
		x.Codes = []string{x.Code}
	}
	if len(x.Codes) > 64 {
		return nil, dto.Invalid("too many codes")
	}
	for _, code := range x.Codes {
		if strings.TrimSpace(code) == "" || utf8.RuneCountInString(code) > 128 || wt.Redact(code) != code {
			return nil, dto.Invalid("invalid code")
		}
	}

	if err := a.store.ChangeRules(ctx, x, remove); err != nil {
		return nil, err
	}
	return a.store.Rules(x.Project), nil
}
