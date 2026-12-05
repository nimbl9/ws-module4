package handler

import (
	"net/http"

	"libapi/internal/model"
	"libapi/internal/mw"
	"libapi/internal/resp"
	"libapi/internal/service"
)

type AuthH struct {
	svc *service.AuthSvc
}

func NewAuthH(svc *service.AuthSvc) *AuthH {
	return &AuthH{svc: svc}
}

func (h *AuthH) Register(w http.ResponseWriter, r *http.Request) {
	in, ok := readBody[model.RegisterIn](w, r)
	if !ok {
		return
	}
	user, err := h.svc.Register(r.Context(), in)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusCreated, user)
}

func (h *AuthH) Login(w http.ResponseWriter, r *http.Request) {
	in, ok := readBody[model.LoginIn](w, r)
	if !ok {
		return
	}
	out, err := h.svc.Login(r.Context(), in)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, out)
}

func (h *AuthH) Me(w http.ResponseWriter, r *http.Request) {
	claims, ok := mw.CurrentUser(r.Context())
	if !ok {
		resp.Fail(w, http.StatusUnauthorized, "MISSING_TOKEN", "нужен токен авторизации")
		return
	}
	user, err := h.svc.Profile(r.Context(), claims.UserID)
	if err != nil {
		fail(w, err)
		return
	}
	resp.Send(w, http.StatusOK, user)
}
