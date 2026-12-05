package mw

import (
	"log"
	"net/http"
	"time"

	"libapi/internal/resp"
)

type tracker struct {
	http.ResponseWriter
	code int
}

func (t *tracker) WriteHeader(c int) {
	t.code = c
	t.ResponseWriter.WriteHeader(c)
}

func Log(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		t := &tracker{ResponseWriter: w, code: http.StatusOK}
		next.ServeHTTP(t, r)
		log.Printf("запрос %s %s -> %d, ушло %s", r.Method, r.URL.RequestURI(), t.code, time.Since(started))
	})
}

func Safe(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if oops := recover(); oops != nil {
				log.Printf("паника на запросе %s %s: %v", r.Method, r.URL.Path, oops)
				resp.Fail(w, http.StatusInternalServerError, "INTERNAL_ERROR", "на сервере что-то пошло не так")
			}
		}()
		next.ServeHTTP(w, r)
	})
}
