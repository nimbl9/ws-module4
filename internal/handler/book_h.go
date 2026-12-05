package handler

import (
	"net/http"
	"strconv"

	"libapi/internal/model"
	"libapi/internal/resp"
	"libapi/internal/service"
)

type BookH struct {
	svc *service.BookSvc
}

func NewBookH(svc *service.BookSvc) *BookH {
	return &BookH{svc: svc}
}

func (h *BookH) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.All(r.Context())
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, list)
}

func (h *BookH) Get(w http.ResponseWriter, r *http.Request) {
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	book, err := h.svc.One(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, book)
}

func (h *BookH) Create(w http.ResponseWriter, r *http.Request) {
	in, ok := readBody[model.BookIn](w, r)
	if !ok {
		return
	}
	book, err := h.svc.Add(r.Context(), in)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusCreated, book)
}

func (h *BookH) Update(w http.ResponseWriter, r *http.Request) {
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	in, ok := readBody[model.BookIn](w, r)
	if !ok {
		return
	}
	book, err := h.svc.Change(r.Context(), id, in)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, book)
}

func (h *BookH) Delete(w http.ResponseWriter, r *http.Request) {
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

func (h *BookH) Search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := model.BookFilter{
		Title:  q.Get("title"),
		Author: q.Get("author"),
		Genre:  q.Get("genre"),
	}
	if raw := q.Get("year"); raw != "" {
		y, err := strconv.Atoi(raw)
		if err != nil {
			resp.Fail(w, http.StatusBadRequest, "BAD_YEAR", "year должен быть числом")
			return
		}
		f.Year = y
	}
	list, err := h.svc.Find(r.Context(), f)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, list)
}
