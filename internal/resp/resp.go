package resp

import (
	"encoding/json"
	"net/http"
)

type Body struct {
	StatusCode   int     `json:"statusCode"`
	IsSuccess    bool    `json:"isSuccess"`
	Result       any     `json:"result"`
	ErrorCode    *string `json:"errorCode"`
	ErrorMessage *string `json:"errorMessage"`
}

func write(w http.ResponseWriter, b Body) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(b.StatusCode)
	_ = json.NewEncoder(w).Encode(b)
}

func Send(w http.ResponseWriter, status int, result any) {
	write(w, Body{StatusCode: status, IsSuccess: true, Result: result})
}

func Fail(w http.ResponseWriter, status int, code, msg string) {
	write(w, Body{StatusCode: status, IsSuccess: false, ErrorCode: &code, ErrorMessage: &msg})
}
