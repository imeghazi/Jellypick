package authn

import (
	"log/slog"
	"net/http"

	"github.com/imeghazi/jellypick/backend/internal/apierr"
)

// CSRFHeader is the request header carrying the double-submit token.
const CSRFHeader = "X-CSRF-Token"

// EnsureCSRFToken writes the double-submit token when the request does not carry
// one yet. It is safe to call on every response: an existing token is left alone.
//
// A failure to generate the token is logged and skipped rather than reported,
// since the next request will try again and the caller has no way to act on it.
func (s *Service) EnsureCSRFToken(w http.ResponseWriter, r *http.Request) {
	if _, err := r.Cookie(CSRFCookieName); err == nil {
		return
	}

	plaintext, _, err := NewToken()
	if err != nil {
		slog.Error("generating the CSRF token failed", "error", err)
		return
	}
	s.cookies.setCSRF(w, plaintext)
}

// CheckCSRF validates the double-submit token on a state-changing request. It
// returns nil when the request may proceed.
//
// The session cookie is SameSite=Lax, which already blocks the common cross-site
// forgery. This check is the second line of defence: it stops a request that
// arrives with a cookie an attacker planted on a sibling subdomain, because that
// attacker cannot read the token the origin issued.
func (s *Service) CheckCSRF(r *http.Request) *apierr.Error {
	cookie, err := r.Cookie(CSRFCookieName)
	if err != nil || cookie.Value == "" {
		return apierr.Forbidden("csrf_token_missing",
			"the request is missing the CSRF token; reload the page and try again")
	}

	if !TokensMatch(cookie.Value, r.Header.Get(CSRFHeader)) {
		return apierr.Forbidden("csrf_token_mismatch",
			"the CSRF token does not match the one issued to this browser")
	}
	return nil
}

// IsSafeMethod reports whether a method is defined not to change state, and is
// therefore exempt from the CSRF check.
func IsSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	default:
		return false
	}
}
