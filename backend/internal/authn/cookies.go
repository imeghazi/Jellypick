package authn

import (
	"net/http"
	"time"

	"github.com/imeghazi/jellypick/backend/internal/config"
)

// Names of the cookies the package reads and writes. They are constants because
// the frontend needs to know the CSRF cookie name to send the matching header.
const (
	// DeviceCookieName identifies a browser that has joined parties as a guest.
	DeviceCookieName = "jellypick_device"
	// CSRFCookieName carries the double-submit CSRF token. It is deliberately
	// readable by the page so the frontend can echo it back in a header.
	CSRFCookieName = "jellypick_csrf"
	// OIDCStateCookieName carries the authorization request state and the
	// post-login destination while the provider redirect is in flight.
	OIDCStateCookieName = "jellypick_oidc_state"
)

// expiredCookie is the lifetime given to a cookie that must be removed. A
// negative MaxAge makes the browser drop the cookie immediately.
const expiredCookie = -time.Second

// cookiePolicy holds the attributes shared by every cookie the package sets.
type cookiePolicy struct {
	// session is the name of the session cookie, taken from the configuration.
	session string
	// device is the name of the guest device cookie.
	device string
	// secure marks the cookies Secure, so they only travel over HTTPS.
	secure bool
	// domain optionally pins the cookies to a domain.
	domain string
	// sessionTTL is how long a session cookie lives.
	sessionTTL time.Duration
}

// newCookiePolicy builds the shared cookie attributes from the configuration.
func newCookiePolicy(cfg *config.Config) cookiePolicy {
	return cookiePolicy{
		session:    cfg.Session.CookieName,
		device:     DeviceCookieName,
		secure:     cfg.Session.CookieSecure,
		domain:     cfg.Session.CookieDomain,
		sessionTTL: cfg.Session.TTL,
	}
}

// build assembles an HTTP cookie with the shared attributes applied.
func (p cookiePolicy) build(name, value string, maxAge time.Duration, httpOnly bool) *http.Cookie {
	cookie := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Domain:   p.domain,
		MaxAge:   int(maxAge.Seconds()),
		Secure:   p.secure,
		HttpOnly: httpOnly,
		// Lax keeps the cookie out of cross-site subrequests while still sending
		// it on a top-level navigation, which the invite links rely on.
		SameSite: http.SameSiteLaxMode,
	}
	return cookie
}

// setSessionFor writes the session cookie carrying an opaque token, living as
// long as the session it names.
func (p cookiePolicy) setSessionFor(w http.ResponseWriter, token string, ttl time.Duration) {
	http.SetCookie(w, p.build(p.session, token, ttl, true))
}

// clearSession expires the session cookie.
func (p cookiePolicy) clearSession(w http.ResponseWriter) {
	http.SetCookie(w, p.build(p.session, "", expiredCookie, true))
}

// setDevice writes the guest device cookie, which outlives any single session so
// a returning guest can recover the identities held on this browser.
func (p cookiePolicy) setDevice(w http.ResponseWriter, token string) {
	http.SetCookie(w, p.build(DeviceCookieName, token, 180*24*time.Hour, true))
}

// clearDevice expires the guest device cookie.
func (p cookiePolicy) clearDevice(w http.ResponseWriter) {
	http.SetCookie(w, p.build(DeviceCookieName, "", expiredCookie, true))
}

// setCSRF writes the double-submit token. It is not HttpOnly on purpose: the
// page has to read it to echo it back in the X-CSRF-Token header.
func (p cookiePolicy) setCSRF(w http.ResponseWriter, token string) {
	http.SetCookie(w, p.build(CSRFCookieName, token, p.sessionTTL, false))
}

// clearCSRF expires the double-submit token.
func (p cookiePolicy) clearCSRF(w http.ResponseWriter) {
	http.SetCookie(w, p.build(CSRFCookieName, "", expiredCookie, false))
}

// setOIDCState writes the short-lived state cookie used while the provider
// redirect is in flight.
func (p cookiePolicy) setOIDCState(w http.ResponseWriter, value string) {
	http.SetCookie(w, p.build(OIDCStateCookieName, value, 5*time.Minute, true))
}

// clearOIDCState expires the state cookie.
func (p cookiePolicy) clearOIDCState(w http.ResponseWriter) {
	http.SetCookie(w, p.build(OIDCStateCookieName, "", expiredCookie, true))
}
