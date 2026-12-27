package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
)

// Read adjacent records in (time,id) order without mixing services.
func surrounding(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	p := q.Get("project")
	id, err := strconv.ParseInt(q.Get("id"), 10, 64)
	if err != nil || projects[p] == nil {
		http.Error(w, "bad request", 400)
		return
	}
	var at int64
	var svc string
	err = db.QueryRowContext(r.Context(), "SELECT at,service FROM events WHERE project=? AND id=? AND kind='log'", p, id).Scan(&at, &svc)
	if errors.Is(err, sql.ErrNoRows) || !valid(p, svc) {
		http.Error(w, "missing", 404)
		return
	}
	if err != nil {
		http.Error(w, "query failed", 500)
		return
	}
	const scope = "SELECT * FROM events WHERE project=? AND service=? AND kind='log' AND "
	rows, err := db.QueryContext(r.Context(), "("+scope+"(at,id)<(?,?) ORDER BY at DESC,id DESC LIMIT 50) UNION ALL ("+scope+"(at,id)>=(?,?) ORDER BY at,id LIMIT 51) ORDER BY at,id", p, svc, at, id, p, svc, at, id)
	if err != nil {
		http.Error(w, "query failed", 500)
		return
	}
	defer rows.Close()
	out := []Row{}
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			http.Error(w, "decode failed", 500)
			return
		}
		out = append(out, e)
	}
	if rows.Err() != nil {
		http.Error(w, "read failed", 500)
		return
	}
	reply(w, out)
}
