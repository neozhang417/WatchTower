package middleware

import (
	"net/http"
	"strings"
	"time"
	"watchtower.local/server/internal/config"
)

func Local(m http.Handler, observe func(time.Time)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Host, "localhost:") && !strings.HasPrefix(r.Host, "127.0.0.1:") {
			http.Error(w, "local only", 403)
			return
		}
		if r.Method != "GET" && (strings.Split(r.Header.Get("Content-Type"), ";")[0] != "application/json" || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host)) {
			http.Error(w, "invalid origin", 403)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/") {
			defer observe(time.Now())
		}
		if q := r.URL.Query(); r.URL.Path != "/api/debug" && q.Get("service") != config.Canonical(q.Get("project"), q.Get("service")) {
			q.Set("service", config.Canonical(q.Get("project"), q.Get("service")))
			r.URL.RawQuery = q.Encode()
		}
		m.ServeHTTP(w, r)
	})
}
