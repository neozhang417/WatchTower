package log

import (
	"bufio"
	"encoding/hex"
	"fmt"
	"net"
	"net/http"
	"strconv"
)

type recorder struct {
	http.ResponseWriter
	status int
}

func (w *recorder) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *recorder) WriteHeader(n int) {
	if w.status == 0 {
		w.status = n
	}
	w.ResponseWriter.WriteHeader(n)
}
func (w *recorder) Write(p []byte) (int, error) {
	if w.status == 0 {
		w.status = 200
	}
	return w.ResponseWriter.Write(p)
}
func (w *recorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	h, ok := w.ResponseWriter.(http.Hijacker)
	if !ok {
		return nil, nil, fmt.Errorf("hijack unavailable")
	}
	conn, rw, err := h.Hijack()
	if err == nil {
		w.status = 101
	}
	return conn, rw, err
}
func (w *recorder) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}
func HTTP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := r.Context()
		trace, parent := r.Header.Get("X-Watchtower-Trace"), r.Header.Get("X-Watchtower-Parent")
		if len(trace) == 24 && len(parent) == 24 {
			_, a := hex.DecodeString(trace)
			_, b := hex.DecodeString(parent)
			if a == nil && b == nil {
				f := Get(base)
				f.Trace = trace
				f.Span = parent
				base = With(base, f)
			}
		}
		ctx, done := StartOutcome(base, "in", r.Method+" "+r.URL.Path)
		rec := &recorder{ResponseWriter: w}
		defer func() {
			if v := recover(); v != nil {
				done(Outcome{Err: Code("panic")})
				panic(v)
			}
			if rec.status == 0 {
				rec.status = 200
			}
			o := Outcome{HTTPStatus: rec.status}
			if rec.status >= 400 {
				o.Err = Code(strconv.Itoa(rec.status))
			}
			done(o)
		}()
		next.ServeHTTP(rec, r.WithContext(ctx))
	})
}
