package mw

import (
	"net/http"

	"libapi/internal/resp"
)

func AllowRoles(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims, ok := CurrentUser(r.Context())
			if !ok {
				resp.Fail(w, http.StatusUnauthorized, "MISSING_TOKEN", "нужен токен авторизации")
				return
			}
			if _, permitted := allowed[claims.Role]; !permitted {
				resp.Fail(w, http.StatusForbidden, "FORBIDDEN", "недостаточно прав для этого действия")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
