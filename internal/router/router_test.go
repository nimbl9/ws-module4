package router

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"libapi/internal/auth"
	"libapi/internal/model"
	"libapi/internal/repo"
	"libapi/internal/resp"
)

type testApp struct {
	h      http.Handler
	hub    *repo.MemHub
	tokens *auth.TokenBox
	dbErr  error
}

func newTestApp() *testApp {
	hub := repo.NewMemHub()
	ctx := context.Background()
	_, _ = hub.Books().Insert(ctx, model.Book{Title: "Чистый код", Author: "Robert Martin", Year: 2008, Genre: "IT", TotalCopies: 3, AvailableCopies: 3})
	_, _ = hub.Books().Insert(ctx, model.Book{Title: "Чистая архитектура", Author: "Robert Martin", Year: 2017, Genre: "IT", TotalCopies: 2, AvailableCopies: 2})
	_, _ = hub.Books().Insert(ctx, model.Book{Title: "Кочевники", Author: "Ильяс Есенберлин", Year: 1976, Genre: "история", TotalCopies: 1, AvailableCopies: 1})
	_, _ = hub.Readers().Insert(ctx, model.Reader{FirstName: "Алихан", LastName: "Серикбаев", Email: "alikhan@mail.kz", Age: 21, IsActive: true})
	_, _ = hub.Readers().Insert(ctx, model.Reader{FirstName: "Дина", LastName: "Нурланова", Email: "dina@mail.kz", Age: 19, IsActive: true})

	tokens := auth.NewTokenBox("unit-test-jwt-secret", time.Hour)
	app := &testApp{hub: hub, tokens: tokens}
	app.h = Build(Deps{
		Books:   hub.Books(),
		Readers: hub.Readers(),
		Loans:   hub.Loans(),
		Users:   hub.Users(),
		Tx:      hub,
		Tokens:  tokens,
		PingDB: func(ctx context.Context) error {
			return app.dbErr
		},
	})
	return app
}

func sendReq(t *testing.T, h http.Handler, method, path, token, body string) (*httptest.ResponseRecorder, resp.Body) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	var env resp.Body
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("ответ не json (%v): %s", err, rec.Body.String())
	}
	return rec, env
}

func (a *testApp) adminToken(t *testing.T) string {
	t.Helper()
	tok, _, err := a.tokens.Mint(1, model.RoleAdmin)
	if err != nil {
		t.Fatalf("не вышло выпустить токен: %v", err)
	}
	return tok
}

func (a *testApp) userToken(t *testing.T) string {
	t.Helper()
	tok, _, err := a.tokens.Mint(2, model.RoleUser)
	if err != nil {
		t.Fatalf("не вышло выпустить токен: %v", err)
	}
	return tok
}

func TestHTTPHealthAndDBStatus(t *testing.T) {
	app := newTestApp()

	rec, env := sendReq(t, app.h, http.MethodGet, "/api/health", "", "")
	if rec.Code != http.StatusOK || !env.IsSuccess {
		t.Fatalf("health: ждали 200, получили %d", rec.Code)
	}

	rec, env = sendReq(t, app.h, http.MethodGet, "/api/health/db", "", "")
	if rec.Code != http.StatusOK || !env.IsSuccess {
		t.Fatalf("health/db: ждали 200, получили %d", rec.Code)
	}

	app.dbErr = errors.New("secret-host:5432 password=topsecret")
	rec, env = sendReq(t, app.h, http.MethodGet, "/api/health/db", "", "")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("health/db при сбое: ждали 503, получили %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "topsecret") {
		t.Fatal("реквизиты бд утекли в ответ")
	}
}

func TestHTTPAuthRegisterLoginAndMe(t *testing.T) {
	app := newTestApp()
	regBody := `{"username":"alikhan","email":"alikhan@auth.kz","password":"password123"}`

	rec, env := sendReq(t, app.h, http.MethodPost, "/api/auth/register", "", regBody)
	if rec.Code != http.StatusCreated || !env.IsSuccess {
		t.Fatalf("регистрация: ждали 201, получили %d (%s)", rec.Code, rec.Body.String())
	}

	rec, _ = sendReq(t, app.h, http.MethodPost, "/api/auth/register", "", `{"username":"alikhan2","email":"alikhan@auth.kz","password":"password123"}`)
	if rec.Code != http.StatusConflict {
		t.Fatalf("дубль email: ждали 409, получили %d", rec.Code)
	}

	rec, _ = sendReq(t, app.h, http.MethodPost, "/api/auth/login", "", `{"email":"alikhan@auth.kz","password":"wrong"}`)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("неверный пароль: ждали 401, получили %d", rec.Code)
	}

	rec, env = sendReq(t, app.h, http.MethodPost, "/api/auth/login", "", `{"email":"alikhan@auth.kz","password":"password123"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("логин: ждали 200, получили %d", rec.Code)
	}
	resMap := env.Result.(map[string]any)
	jwtStr := resMap["token"].(string)

	rec, env = sendReq(t, app.h, http.MethodGet, "/api/auth/me", jwtStr, "")
	if rec.Code != http.StatusOK || !env.IsSuccess {
		t.Fatalf("auth/me: ждали 200, получили %d", rec.Code)
	}
}

func TestHTTPRoleAuthorizationMatrix(t *testing.T) {
	app := newTestApp()
	userTok := app.userToken(t)
	admTok := app.adminToken(t)
	expTok, _, _ := app.tokens.MintCustom(2, model.RoleUser, -time.Minute)

	if rec, _ := sendReq(t, app.h, http.MethodGet, "/api/books", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("без токена: ждали 401, получили %d", rec.Code)
	}
	if rec, _ := sendReq(t, app.h, http.MethodGet, "/api/books", "broken.jwt.value", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("битый токен: ждали 401, получили %d", rec.Code)
	}
	if rec, _ := sendReq(t, app.h, http.MethodGet, "/api/books", expTok, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("просроченный токен: ждали 401, получили %d", rec.Code)
	}

	if rec, _ := sendReq(t, app.h, http.MethodGet, "/api/books", userTok, ""); rec.Code != http.StatusOK {
		t.Fatalf("USER GET /api/books: ждали 200, получили %d", rec.Code)
	}
	if rec, _ := sendReq(t, app.h, http.MethodGet, "/api/books/search?author=Martin", userTok, ""); rec.Code != http.StatusOK {
		t.Fatalf("USER search: ждали 200, получили %d", rec.Code)
	}

	bookPayload := `{"title":"Абай жолы","author":"Мухтар Ауэзов","year":1942,"genre":"роман","totalCopies":2}`
	if rec, _ := sendReq(t, app.h, http.MethodPost, "/api/books", userTok, bookPayload); rec.Code != http.StatusForbidden {
		t.Fatalf("USER POST /api/books: ждали 403, получили %d", rec.Code)
	}
	if rec, _ := sendReq(t, app.h, http.MethodGet, "/api/readers", userTok, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("USER GET /api/readers: ждали 403, получили %d", rec.Code)
	}
	if rec, _ := sendReq(t, app.h, http.MethodGet, "/api/statistics", userTok, ""); rec.Code != http.StatusForbidden {
		t.Fatalf("USER GET /api/statistics: ждали 403, получили %d", rec.Code)
	}

	if rec, _ := sendReq(t, app.h, http.MethodPost, "/api/books", admTok, bookPayload); rec.Code != http.StatusCreated {
		t.Fatalf("ADMIN POST /api/books: ждали 201, получили %d", rec.Code)
	}
}

func TestHTTPBooksCRUDAndSearch(t *testing.T) {
	app := newTestApp()
	adm := app.adminToken(t)

	rec, _ := sendReq(t, app.h, http.MethodPost, "/api/books", adm, `{"title":"Слово назидания","author":"Абай Кунанбаев","year":1904,"genre":"философия","totalCopies":2}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("создание книги: ждали 201, получили %d", rec.Code)
	}

	if rec, _ := sendReq(t, app.h, http.MethodGet, "/api/books/4", adm, ""); rec.Code != http.StatusOK {
		t.Fatalf("чтение книги: ждали 200, получили %d", rec.Code)
	}

	if rec, _ := sendReq(t, app.h, http.MethodPut, "/api/books/4", adm, `{"title":"Слова назидания","author":"Абай Кунанбаев","year":1904,"genre":"философия","totalCopies":5}`); rec.Code != http.StatusOK {
		t.Fatalf("обновление книги: ждали 200, получили %d", rec.Code)
	}

	rec, env := sendReq(t, app.h, http.MethodGet, "/api/books/search?author=Martin&genre=IT", adm, "")
	if rec.Code != http.StatusOK || len(env.Result.([]any)) != 2 {
		t.Fatalf("поиск: ждали 2 книги, получили %v", env.Result)
	}

	if rec, _ := sendReq(t, app.h, http.MethodDelete, "/api/books/4", adm, ""); rec.Code != http.StatusOK {
		t.Fatalf("удаление книги: ждали 200, получили %d", rec.Code)
	}
}

func TestHTTPBadInputRoutesAndMethods(t *testing.T) {
	app := newTestApp()
	adm := app.adminToken(t)

	if rec, _ := sendReq(t, app.h, http.MethodPost, "/api/books", adm, `{"title":`); rec.Code != http.StatusBadRequest {
		t.Fatalf("битый json: ждали 400, получили %d", rec.Code)
	}
	if rec, _ := sendReq(t, app.h, http.MethodGet, "/api/books/abc", adm, ""); rec.Code != http.StatusBadRequest {
		t.Fatalf("кривой id: ждали 400, получили %d", rec.Code)
	}
	if rec, _ := sendReq(t, app.h, http.MethodGet, "/api/unknown", adm, ""); rec.Code != http.StatusNotFound {
		t.Fatalf("неизвестный путь: ждали 404, получили %d", rec.Code)
	}

	rec, _ := sendReq(t, app.h, http.MethodDelete, "/api/health", "", "")
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != "GET" {
		t.Fatalf("неверный метод: ждали 405 Allow=GET, получили %d Allow=%q", rec.Code, rec.Header().Get("Allow"))
	}
}

func TestHTTPFullLoanAndStatisticsFlow(t *testing.T) {
	app := newTestApp()
	adm := app.adminToken(t)

	if rec, _ := sendReq(t, app.h, http.MethodPost, "/api/loans", adm, `{"bookId":3,"readerId":1}`); rec.Code != http.StatusCreated {
		t.Fatalf("выдача: ждали 201, получили %d", rec.Code)
	}
	if rec, _ := sendReq(t, app.h, http.MethodPost, "/api/loans", adm, `{"bookId":3,"readerId":2}`); rec.Code != http.StatusConflict {
		t.Fatalf("выдача без экземпляров: ждали 409, получили %d", rec.Code)
	}
	if rec, _ := sendReq(t, app.h, http.MethodPut, "/api/loans/1/return", adm, ""); rec.Code != http.StatusOK {
		t.Fatalf("возврат: ждали 200, получили %d", rec.Code)
	}
	if rec, _ := sendReq(t, app.h, http.MethodPut, "/api/loans/1/return", adm, ""); rec.Code != http.StatusConflict {
		t.Fatalf("повторный возврат: ждали 409, получили %d", rec.Code)
	}
	if rec, _ := sendReq(t, app.h, http.MethodGet, "/api/statistics", adm, ""); rec.Code != http.StatusOK {
		t.Fatalf("статистика: ждали 200, получили %d", rec.Code)
	}
}
