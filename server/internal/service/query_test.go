package service

import (
	"context"
	"net/url"
	"testing"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/config"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/model"
	"watchtower.local/server/internal/repository"
)

type statsFixture struct{ repository.Store }

func (statsFixture) Rules(string) []model.Rule {
	return []model.Rule{{Project: "WatchTower", Service: "server", Name: "op", Code: "skip"}}
}
func (statsFixture) Search(_ context.Context, _ dto.Search, visit func(model.Row)) (*dto.Snapshot, error) {
	for _, code := range []string{"slow", "slow", "busy", "skip"} {
		visit(model.Row{Event: wt.Event{Project: "WatchTower", Service: "server", Name: "op", Kind: "in", Failed: true, At: 15, Value: 9, Fields: wt.Fields{Code: code}}})
	}
	return &dto.Snapshot{}, nil
}
func TestAggregateWithoutMySQL(t *testing.T) {
	c := config.Defaults()
	c.GroupLimit = 1
	c.PageSize = 2
	a := New(c, statsFixture{})
	q := url.Values{"project": {"WatchTower"}, "kind": {"in"}, "from": {"10"}, "to": {"20"}, "group": {"code"}, "failed": {"1"}}
	v, err := a.Query(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	data := v.(map[string]any)
	groups := data["groups"].([]*model.Stats)
	if len(groups) != 1 || groups[0].Count != 2 || groups[0].Label != "slow" || data["total"].(model.Stats).Failed != 3 || len(data["rows"].([]model.Row)) != 2 {
		t.Fatal(data)
	}
}
