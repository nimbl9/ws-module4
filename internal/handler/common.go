package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"libapi/internal/resp"
	"libapi/internal/service"
)

func fail(w http.ResponseWriter, err error) {
	var f *service.Fault
	if !errors.As(err, &f) {
		resp.Fail(w, http.StatusInternalServerError, "INTERNAL_ERROR", "на сервере что-то пошло не так")
		return
	}

	status := http.StatusInternalServerError
	switch f.Kind {
	case service.KindInvalid:
		status = http.StatusBadRequest
	case service.KindUnauth:
		status = http.StatusUnauthorized
	case service.KindForbid:
		status = http.StatusForbidden
	case service.KindMissing:
		status = http.StatusNotFound
	case service.KindClash:
		status = http.StatusConflict
	case service.KindUnavailable:
		status = http.StatusServiceUnavailable
	}
	resp.Fail(w, status, f.Code, f.Msg)
}

func idFrom(w http.ResponseWriter, r *http.Request) (int, bool) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id <= 0 {
		resp.Fail(w, http.StatusBadRequest, "BAD_ID", "id должен быть положительным числом")
		return 0, false
	}
	return id, true
}

func readBody[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var v T
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&v); err != nil {
		resp.Fail(w, http.StatusBadRequest, "INVALID_JSON", "не получилось прочитать json из запроса")
		return v, false
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		resp.Fail(w, http.StatusBadRequest, "INVALID_JSON", "в теле запроса лишние данные после json")
		return v, false
	}
	return v, true
}
