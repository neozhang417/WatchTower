package tests

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"testing"

	"gorm.io/gorm"
	wt "watchtower.local/sdk/log"
	"watchtower.local/server/internal/dao"
	"watchtower.local/server/internal/dto"
	"watchtower.local/server/internal/model"
)

func TestBoundValues(t *testing.T) {
	isolatedStore(t)
	const value = "O'Brien 中文 ? ; %_ @name \\test"
	one := event(1234, value)
	one.Trace = value
	one.Extra.Tags = map[string]string{"region": value}
	one.Extra.Payload, _ = json.Marshal(map[string]string{"text": value})
	send(t, []wt.Event{one, event(1235, "other")}, "quoted", 204)
	for k, v := range map[string]string{"q": value, "trace": value, "tag.region": value, "expr": "payload.text = " + strconv.Quote(value)} {
		out := logs(t, 1000, 2000, url.Values{k: {v}}.Encode())
		if out.Total.Count != 1 || len(out.Rows) != 1 || out.Rows[0].Message != value {
			t.Fatalf("literal mismatch for %s", k)
		}
	}
	for _, part := range []string{"order=unknown", "tag.invalid.name=a", "expr=unknown_column%3Dx", "ceiling=not-a-number"} {
		apiCall(t, "GET", "query?project=InterviewAgent&kind=log&from=1&to=2000&"+part, "", 400)
	}
	rule := dto.RuleChange{Rule: model.Rule{Project: one.Project, Service: one.Service, Name: value}, Codes: []string{value, "ok", value}}
	for _, remove := range []bool{false, true} {
		if err := repo.ChangeRules(context.Background(), rule, remove); err != nil {
			t.Fatal(err)
		}
		rows := repo.Rules(one.Project)
		if remove && len(rows) != 0 || !remove && (len(rows) != 2 || rows[0].Name != value) {
			t.Fatal(rows)
		}
	}
	if logs(t, 1, 2000, "").Total.Count != 2 {
		t.Fatal("unexpected data change")
	}
}

func TestGORMAlarmValues(t *testing.T) {
	isolatedStore(t)
	const project = "InterviewAgent"
	const word = "O'Brien 中文 ? @name"
	if err := repo.CreateAlarm(project, model.Alarm{Signal: "keyword", Service: "rag", Keyword: word, Minutes: 1}, 0); err != nil {
		t.Fatal(err)
	}
	get := func() model.Alarm {
		rows, err := repo.AlarmList(project)
		if err != nil || len(rows) != 1 || rows[0].Keyword != word {
			t.Fatal(rows, err)
		}
		return rows[0]
	}
	id := get().ID
	if err := repo.DeleteAlarm("WatchTower", id); err != nil {
		t.Fatal(err)
	}
	for _, mute := range []int64{321, 0} {
		if err := repo.Mute(project, id, mute); err != nil || get().Muted != mute {
			t.Fatal(err)
		}
	}
	for i, v := range []sql.NullFloat64{{Valid: true, Float64: 4}, {Valid: true, Float64: 0}, {}} {
		if err := repo.SaveState(get(), int64(i+1), v, i == 0); err != nil {
			t.Fatal(err)
		}
		if alarm := get(); alarm.Active != (i == 0) || alarm.Last != v {
			t.Fatal(alarm)
		}
	}
}

func TestBoundBatchRollback(t *testing.T) {
	isolatedStore(t)
	db.SetMaxOpenConns(1)
	batch := make([]wt.Event, 513)
	for i := range batch {
		batch[i] = event(1000+int64(i), "O'Brien ?")
	}
	fail := errors.New("checkpoint failure")
	if committed, err := repo.Write(batch, "retry", func(*gorm.DB) error { return fail }); committed || !errors.Is(err, fail) {
		t.Fatal(committed, err)
	}
	if logs(t, 1, 2000, "").Total.Count != 0 {
		t.Fatal("partial commit")
	}
	const file = "O'Brien ?"
	for i := int64(1); i <= 2; i++ {
		token := "retry"
		if i == 2 {
			token = "next"
			batch = nil
		}
		ok, err := repo.Write(batch, token, dao.Checkpoint(file, 4, i, 1000))
		if err != nil || !ok {
			t.Fatal(ok, err)
		}
		if inode, pos, stamp := repo.Offset(file); inode != 4 || pos != i || stamp != 1000 {
			t.Fatal(inode, pos, stamp)
		}
	}
	if logs(t, 1, 2000, "").Total.Count != 513 {
		t.Fatal("replay mismatch")
	}
}

func TestIncidentLastSeenOutOfOrder(t *testing.T) {
	isolatedStore(t)
	for _, at := range []int64{100, 300, 200} {
		e := event(at, "timed out")
		e.Level = "ERROR"
		e.Failed = true
		if ok, err := repo.Append([]wt.Event{e}, ""); !ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	var count int
	var last int64
	if err := db.QueryRow("SELECT COUNT(*),MAX(last_seen) FROM incident_refs").Scan(&count, &last); err != nil || count != 1 || last != 300 {
		t.Fatal(count, last, err)
	}
}
