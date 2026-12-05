package router

import (
	"context"
	"database/sql"
	"net/http"
	"strings"

	"libapi/internal/auth"
	"libapi/internal/db"
	"libapi/internal/handler"
	"libapi/internal/model"
	"libapi/internal/mw"
	"libapi/internal/repo"
	"libapi/internal/resp"
	"libapi/internal/service"
)

var knownMethods = []string{
	http.MethodGet,
	http.MethodPost,
	http.MethodPut,
	http.MethodDelete,
}

type Deps struct {
	Books   repo.BookStore
	Readers repo.ReaderStore
	Loans   repo.LoanStore
	Users   repo.UserStore
	Tx      repo.TxGate
	Tokens  *auth.TokenBox
	PingDB  handler.Pinger
}

func BuildWithPool(pool *sql.DB, tokens *auth.TokenBox) http.Handler {
	return Build(Deps{
		Books:   repo.NewBookRepo(pool),
		Readers: repo.NewReaderRepo(pool),
		Loans:   repo.NewLoanRepo(pool),
		Users:   repo.NewUserRepo(pool),
		Tx:      repo.NewTxBox(pool),
		Tokens:  tokens,
		PingDB: func(ctx context.Context) error {
			return db.Check(ctx, pool)
		},
	})
}

func chain(h http.HandlerFunc, wraps ...func(http.Handler) http.Handler) http.Handler {
	var cur http.Handler = h
	for i := len(wraps) - 1; i >= 0; i-- {
		cur = wraps[i](cur)
	}
	return cur
}

func mountPublic(mux *http.ServeMux, health *handler.HealthH, authH *handler.AuthH) {
	mux.HandleFunc("GET /api/health", health.App)
	mux.HandleFunc("GET /api/health/db", health.DB)
	mux.HandleFunc("POST /api/auth/register", authH.Register)
	mux.HandleFunc("POST /api/auth/login", authH.Login)
}

func mountProtected(
	mux *http.ServeMux,
	tokens *auth.TokenBox,
	authH *handler.AuthH,
	books *handler.BookH,
	readers *handler.ReaderH,
	loans *handler.LoanH,
) {
	jwtGuard := mw.RequireJWT(tokens)
	anyMember := mw.AllowRoles(model.RoleUser, model.RoleAdmin)
	onlyAdmin := mw.AllowRoles(model.RoleAdmin)

	mux.Handle("GET /api/auth/me", chain(authH.Me, jwtGuard, anyMember))

	mux.Handle("GET /api/books", chain(books.List, jwtGuard, anyMember))
	mux.Handle("GET /api/books/search", chain(books.Search, jwtGuard, anyMember))
	mux.Handle("GET /api/books/{id}", chain(books.Get, jwtGuard, anyMember))
	mux.Handle("POST /api/books", chain(books.Create, jwtGuard, onlyAdmin))
	mux.Handle("PUT /api/books/{id}", chain(books.Update, jwtGuard, onlyAdmin))
	mux.Handle("DELETE /api/books/{id}", chain(books.Delete, jwtGuard, onlyAdmin))

	mux.Handle("GET /api/readers", chain(readers.List, jwtGuard, onlyAdmin))
	mux.Handle("GET /api/readers/search", chain(readers.List, jwtGuard, onlyAdmin))
	mux.Handle("GET /api/readers/{id}", chain(readers.Get, jwtGuard, onlyAdmin))
	mux.Handle("POST /api/readers", chain(readers.Create, jwtGuard, onlyAdmin))
	mux.Handle("PUT /api/readers/{id}", chain(readers.Update, jwtGuard, onlyAdmin))
	mux.Handle("DELETE /api/readers/{id}", chain(readers.Delete, jwtGuard, onlyAdmin))
	mux.Handle("GET /api/readers/{id}/loans", chain(readers.History, jwtGuard, onlyAdmin))

	mux.Handle("GET /api/loans", chain(loans.List, jwtGuard, onlyAdmin))
	mux.Handle("GET /api/loans/active", chain(loans.Active, jwtGuard, onlyAdmin))
	mux.Handle("GET /api/loans/{id}", chain(loans.Get, jwtGuard, onlyAdmin))
	mux.Handle("POST /api/loans", chain(loans.Create, jwtGuard, onlyAdmin))
	mux.Handle("PUT /api/loans/{id}/return", chain(loans.Return, jwtGuard, onlyAdmin))

	mux.Handle("GET /api/statistics", chain(loans.Stats, jwtGuard, onlyAdmin))
}

func dispatch(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}

		allowed := make([]string, 0, len(knownMethods))
		for _, m := range knownMethods {
			probe := *r
			probe.Method = m
			if _, p := mux.Handler(&probe); p != "" {
				allowed = append(allowed, m)
			}
		}
		if len(allowed) > 0 {
			w.Header().Set("Allow", strings.Join(allowed, ", "))
			resp.Fail(w, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "для этого адреса такой метод не подходит")
			return
		}
		resp.Fail(w, http.StatusNotFound, "ROUTE_NOT_FOUND", "такого маршрута нет")
	})
}

func Build(d Deps) http.Handler {
	bookSvc := service.NewBookSvc(d.Books, d.Tx)
	readerSvc := service.NewReaderSvc(d.Readers, d.Tx)
	loanSvc := service.NewLoanSvc(d.Loans, d.Readers, d.Tx)
	statSvc := service.NewStatSvc(d.Loans)
	authSvc := service.NewAuthSvc(d.Users, d.Tokens)

	healthH := handler.NewHealthH(d.PingDB)
	authH := handler.NewAuthH(authSvc)
	bookH := handler.NewBookH(bookSvc)
	readerH := handler.NewReaderH(readerSvc, loanSvc)
	loanH := handler.NewLoanH(loanSvc, statSvc)

	mux := http.NewServeMux()
	mountPublic(mux, healthH, authH)
	mountProtected(mux, d.Tokens, authH, bookH, readerH, loanH)

	return mw.Log(mw.Safe(dispatch(mux)))
}
