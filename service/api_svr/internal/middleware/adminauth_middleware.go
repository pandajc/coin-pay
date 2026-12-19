// Code scaffolded by goctl. Safe to edit.
// goctl 1.10.1

package middleware

import (
	"crypto/subtle"
	"net/http"
)

type AdminAuthMiddleware struct {
	adminKey string
}

func NewAdminAuthMiddleware(adminKey string) *AdminAuthMiddleware {
	return &AdminAuthMiddleware{adminKey: adminKey}
}

func (m *AdminAuthMiddleware) Handle(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := r.Header.Get("X-Admin-Key")
		if key == "" ||
			subtle.ConstantTimeCompare([]byte(key), []byte(m.adminKey)) != 1 {
			http.Error(w, "invalid admin key", http.StatusUnauthorized)
			return
		}
		// TODO(td_v3 §10.4)：生产加 IP 白名单 / 内网限制
		next(w, r)
	}
}
