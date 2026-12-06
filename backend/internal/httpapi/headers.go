package httpapi

import (
	"net/http"
	"net/url"
	"strings"
)

// securityHeaders builds the middleware that sets the browser hardening headers
// on every response, API and interface alike.
//
// The content security policy only admits the application's own origin and the
// poster host, so an injected script or a stray third-party resource is refused
// by the browser. Framing is refused outright, which rules out clickjacking.
func (s *Server) securityHeaders(next http.Handler) http.Handler {
	imageSources := "'self' data:"
	if origin := originOf(s.cfg.TMDB.ImageBase); origin != "" {
		imageSources += " " + origin
	}

	policy := strings.Join([]string{
		"default-src 'self'",
		"script-src 'self'",
		"style-src 'self'",
		"img-src " + imageSources,
		"connect-src 'self'",
		"font-src 'self'",
		"object-src 'none'",
		"base-uri 'none'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")

	https := strings.HasPrefix(strings.ToLower(s.cfg.Server.PublicBaseURL), "https://")

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("Content-Security-Policy", policy)
		header.Set("X-Frame-Options", "DENY")
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("Referrer-Policy", "same-origin")
		header.Set("Cross-Origin-Opener-Policy", "same-origin")
		header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		if https {
			header.Set("Strict-Transport-Security", "max-age=31536000")
		}
		next.ServeHTTP(w, r)
	})
}

// originOf reduces an absolute URL to its scheme and host, or returns an empty
// string when it is not an absolute http(s) URL.
func originOf(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host
}
