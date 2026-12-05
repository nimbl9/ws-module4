package mw

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"libapi/internal/auth"
	"libapi/internal/resp"
)

type ctxKey struct{}

func CurrentUser(ctx context.Context) (*auth.Claims, bool) {
	cl, ok := ctx.Value(ctxKey{}).(*auth.Claims)
	return cl, ok
}

func RequireJWT(tokens *auth.TokenBox) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hdr := strings.TrimSpace(r.Header.Get("Authorization"))
			if hdr == "" {
				resp.Fail(w, http.StatusUnauthorized, "MISSING_TOKEN", "нужен токен авторизации")
				return
			}
			scheme, raw, ok := strings.Cut(hdr, " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(raw) == "" {
				resp.Fail(w, http.StatusUnauthorized, "INVALID_TOKEN", "неверный формат заголовка авторизации")
				return
			}

			claims, err := tokens.Parse(strings.TrimSpace(raw))
			if err != nil {
				if errors.Is(err, auth.ErrExpiredToken) {
					resp.Fail(w, http.StatusUnauthorized, "TOKEN_EXPIRED", "срок действия токена истёк")
					return
				}
				resp.Fail(w, http.StatusUnauthorized, "INVALID_TOKEN", "токен недействителен")
				return
			}

			ctx := context.WithValue(r.Context(), ctxKey{}, claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
