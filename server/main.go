package main

import (
	"encoding/json"
	"log"
	"net/http"
	"time"
)

func routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/projects", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode([]string{"InterviewAgent", "ZTimer"})
	})
	mux.Handle("/", http.FileServer(http.Dir("web/dist")))
	return mux
}
func main() {
	s := http.Server{Addr: "127.0.0.1:8787", Handler: routes(), ReadHeaderTimeout: 5 * time.Second}
	log.Println("http://localhost:8787")
	log.Fatal(s.ListenAndServe())
}
