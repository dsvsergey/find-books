package web

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"io"
	"net/http"

	"findbooks/internal/i18n"
)

const csp = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; connect-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

// enterPage follows a link with the key. The cookie is SameSite=Strict, so a
// redirect out of another site's link would not carry it; a page of our own
// that moves on does.
const enterPage = `<!doctype html><meta charset="utf-8"><title>findbooks</title><link rel="icon" href="/icon.svg"><meta http-equiv="refresh" content="0;url=/">`

const maxBody = 64 << 10

// secret returns 256 random bits; crypto/rand never fails.
func secret() string {
	b := make([]byte, 32)
	rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func same(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// protect lets through only requests of this computer's browser that was
// opened with the key. The Host check stops DNS rebinding, the Origin check
// stops other sites from posting.
func (s *Server) protect(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		if r.Host != s.hosts[0] && r.Host != s.hosts[1] {
			forbid(w)
			return
		}
		if r.Method == http.MethodGet && r.URL.Path == "/" && same(r.URL.Query().Get("key"), s.key) {
			http.SetCookie(w, &http.Cookie{Name: s.cookieName, Value: s.cookie, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			h.Set("Cache-Control", "no-store")
			h.Set("Content-Type", "text/html; charset=utf-8")
			io.WriteString(w, enterPage)
			return
		}
		if c, err := r.Cookie(s.cookieName); err != nil || !same(c.Value, s.cookie) {
			forbid(w)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Header.Get("Origin") != "http://"+r.Host {
			forbid(w)
			return
		}
		limit := int64(maxBody)
		if r.URL.Path == "/api/upload" {
			limit = maxUpload
		}
		r.Body = http.MaxBytesReader(w, r.Body, limit)
		next.ServeHTTP(w, r)
	})
}

func forbid(w http.ResponseWriter) { http.Error(w, i18n.T(i18n.KeyWebForbidden), http.StatusForbidden) }
