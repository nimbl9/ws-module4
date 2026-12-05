package handler

import (
	"context"
	"net/http"

	"libapi/internal/resp"
)

type Pinger func(ctx context.Context) error

type HealthH struct {
	ping Pinger
}

func NewHealthH(ping Pinger) *HealthH {
	return &HealthH{ping: ping}
}

func (h *HealthH) App(w http.ResponseWriter, r *http.Request) {
	resp.Send(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *HealthH) DB(w http.ResponseWriter, r *http.Request) {
	if h.ping == nil || h.ping(r.Context()) != nil {
		resp.Fail(w, http.StatusServiceUnavailable, "DB_UNAVAILABLE", "база данных временно недоступна")
		return
	}
	resp.Send(w, http.StatusOK, map[string]string{"database": "connected"})
}
