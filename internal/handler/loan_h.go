package handler

import (
	"net/http"

	"libapi/internal/model"
	"libapi/internal/resp"
	"libapi/internal/service"
)

type LoanH struct {
	svc   *service.LoanSvc
	stats *service.StatSvc
}

func NewLoanH(svc *service.LoanSvc, stats *service.StatSvc) *LoanH {
	return &LoanH{svc: svc, stats: stats}
}

func (h *LoanH) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.All(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, list)
}

func (h *LoanH) Active(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.Active(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, list)
}

func (h *LoanH) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	loan, err := h.svc.One(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, loan)
}

func (h *LoanH) Create(w http.ResponseWriter, r *http.Request) {
	in, ok := readBody[model.LoanIn](w, r)
	if !ok {
		return
	}
	loan, err := h.svc.Issue(r.Context(), in)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusCreated, loan)
}

func (h *LoanH) Return(w http.ResponseWriter, r *http.Request) {
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	loan, err := h.svc.Return(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, loan)
}

func (h *LoanH) Stats(w http.ResponseWriter, r *http.Request) {
	st, err := h.stats.Collect(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, st)
}
