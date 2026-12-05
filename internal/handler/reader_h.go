package handler

import (
	"net/http"

	"libapi/internal/model"
	"libapi/internal/resp"
	"libapi/internal/service"
)

type ReaderH struct {
	svc   *service.ReaderSvc
	loans *service.LoanSvc
}

func NewReaderH(svc *service.ReaderSvc, loans *service.LoanSvc) *ReaderH {
	return &ReaderH{svc: svc, loans: loans}
}

func (h *ReaderH) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.All(r.Context(), r.URL.Query().Get("name"))
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, list)
}

func (h *ReaderH) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	reader, err := h.svc.One(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, reader)
}

func (h *ReaderH) Create(w http.ResponseWriter, r *http.Request) {
	in, ok := readBody[model.ReaderIn](w, r)
	if !ok {
		return
	}
	reader, err := h.svc.Add(r.Context(), in)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusCreated, reader)
}

func (h *ReaderH) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	in, ok := readBody[model.ReaderIn](w, r)
	if !ok {
		return
	}
	reader, err := h.svc.Change(r.Context(), id, in)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, reader)
}

func (h *ReaderH) Delete(w http.ResponseWriter, r *http.Request) {
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	if err := h.svc.Remove(r.Context(), id); err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, map[string]int{"deletedId": id})
}

func (h *ReaderH) History(w http.ResponseWriter, r *http.Request) {
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	list, err := h.loans.History(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, list)
}
