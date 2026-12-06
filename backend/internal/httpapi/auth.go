package httpapi

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"golang.org/x/oauth2"

	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// principalKey types the context key holding the authenticated caller.
type principalKey struct{}

// withPrincipal returns a context carrying the authenticated caller.
func withPrincipal(ctx context.Context, principal authn.Principal) context.Context {
	return context.WithValue(ctx, principalKey{}, principal)
}

// principalFrom returns the caller stored in the context, or the anonymous
// principal when the request was not authenticated.
func principalFrom(ctx context.Context) authn.Principal {
	if principal, ok := ctx.Value(principalKey{}).(authn.Principal); ok {
		return principal
	}
	return authn.Principal{}
}

// authenticate resolves the caller behind a request and stores it in the context
// so downstream handlers can read it without repeating the lookup.
//
// An unauthenticated request is not an error here: the middleware always runs,
// and requireAuth decides whether a route needs a caller.
func (s *Server) authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal, err := s.auth.Authenticate(r.Context(), r)
		if err != nil {
			writeError(w, s.logger, apierr.Internal("the server could not read your session"))
			return
		}

		next.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), principal)))
	})
}

// requireAuth rejects a request that carries no usable session.
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		principal := principalFrom(r.Context())
		if principal.IsAnonymous() {
			writeError(w, s.logger, apierr.Unauthorized("authentication_required",
				"you must be signed in to perform this action"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// requireCSRF rejects a state-changing request whose header does not echo the
// double-submit token issued to this browser.
func (s *Server) requireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if authn.IsSafeMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}

		if err := s.auth.CheckCSRF(r); err != nil {
			writeError(w, s.logger, err)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// csrfCookie makes sure every response carries the double-submit token, so the
// first state-changing request from a fresh browser can echo it back.
func (s *Server) csrfCookie(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.auth.EnsureCSRFToken(w, r)
		next.ServeHTTP(w, r)
	})
}

// localLoginRequest is the body of the break-glass sign-in.
type localLoginRequest struct {
	// Username is the break-glass account name.
	Username string `json:"username"`
	// Password is the break-glass account password.
	Password string `json:"password"`
}

// handleAuthConfig reports which sign-in mechanisms are available, so the login
// page can render the right controls without probing each one.
func (s *Server) handleAuthConfig(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, authConfigResponse{
		OIDCEnabled:      s.oidc.Enabled(),
		OIDCProviderName: s.oidc.ProviderName(),
		// The break-glass login is only advertised to a client on an allowed
		// network, so it does not even appear on the page from outside.
		LocalEnabled: s.local.AllowedFrom(r),
	})
}

// authConfigResponse is the payload of the authentication configuration endpoint.
type authConfigResponse struct {
	// OIDCEnabled reports whether the identity provider is configured.
	OIDCEnabled bool `json:"oidc_enabled"`
	// OIDCProviderName is the label shown on the provider button.
	OIDCProviderName string `json:"oidc_provider_name,omitempty"`
	// LocalEnabled reports whether the break-glass login is available.
	LocalEnabled bool `json:"local_enabled"`
}

// handleOIDCLogin starts the authorization code flow.
func (s *Server) handleOIDCLogin(w http.ResponseWriter, r *http.Request) {
	if !s.oidc.Enabled() {
		writeError(w, s.logger, apierr.NotFound("oidc_disabled",
			"the identity provider is not configured on this instance"))
		return
	}

	state, _, err := authn.NewToken()
	if err != nil {
		writeError(w, s.logger, apierr.Internal("the server could not start the sign-in"))
		return
	}

	// The PKCE verifier binds the code to this browser: a code intercepted on its
	// way back cannot be redeemed without the verifier held in the state cookie.
	verifier := oauth2.GenerateVerifier()

	s.auth.SetOIDCState(w, encodeOIDCState(state, verifier, safeReturnTo(r.URL.Query().Get("return_to"))))
	http.Redirect(w, r, s.oidc.AuthCodeURL(state, verifier), http.StatusFound)
}

// oidcStateSeparator splits the fields of the state cookie. None of the state,
// the verifier or a validated return path can contain it.
const oidcStateSeparator = "|"

// encodeOIDCState packs what the callback needs into the state cookie value.
func encodeOIDCState(state, verifier, returnTo string) string {
	return state + oidcStateSeparator + verifier + oidcStateSeparator + returnTo
}

// decodeOIDCState unpacks the state cookie value, reporting false when it is
// malformed.
func decodeOIDCState(value string) (state, verifier, returnTo string, ok bool) {
	parts := strings.SplitN(value, oidcStateSeparator, 3)
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" {
		return "", "", "", false
	}
	return parts[0], parts[1], parts[2], true
}

// handleOIDCCallback completes the authorization code flow.
func (s *Server) handleOIDCCallback(w http.ResponseWriter, r *http.Request) {
	if !s.oidc.Enabled() {
		writeError(w, s.logger, apierr.NotFound("oidc_disabled",
			"the identity provider is not configured on this instance"))
		return
	}

	stateCookie, err := r.Cookie(authn.OIDCStateCookieName)
	if err != nil || stateCookie.Value == "" {
		writeError(w, s.logger, apierr.BadRequest("state_missing",
			"the sign-in attempt has expired; please start again"))
		return
	}

	expected, verifier, returnTo, valid := decodeOIDCState(stateCookie.Value)
	if !valid {
		s.auth.ClearOIDCState(w)
		writeError(w, s.logger, apierr.BadRequest("state_invalid",
			"the sign-in attempt is malformed; please start again"))
		return
	}

	received := r.URL.Query().Get("state")
	if subtle.ConstantTimeCompare([]byte(expected), []byte(received)) != 1 {
		s.auth.ClearOIDCState(w)
		writeError(w, s.logger, apierr.Unauthorized("state_mismatch",
			"the sign-in attempt did not come from this browser"))
		return
	}

	if failure := r.URL.Query().Get("error"); failure != "" {
		s.auth.ClearOIDCState(w)
		writeError(w, s.logger, apierr.Unauthorized("provider_denied",
			"the identity provider declined the sign-in"))
		return
	}

	identity, err := s.oidc.Exchange(r.Context(), r.URL.Query().Get("code"), expected, verifier)
	if err != nil {
		s.auth.ClearOIDCState(w)
		s.logger.Error("the provider exchange failed", "error", err)
		writeError(w, s.logger, apierr.Unauthorized("provider_exchange_failed",
			"the identity provider could not be reached"))
		return
	}

	user, err := s.auth.ProvisionMember(r.Context(), identity)
	if err != nil {
		s.auth.ClearOIDCState(w)
		s.logger.Error("provisioning the member account failed", "error", err)
		writeError(w, s.logger, apierr.Internal("the member account could not be created"))
		return
	}

	_, err = s.auth.OpenSession(r.Context(), w, authn.SessionRequest{
		UserID:    user.ID,
		IP:        authn.ClientIP(r, authn.ProxyPolicyFrom(s.cfg)),
		UserAgent: r.UserAgent(),
	})
	if err != nil {
		s.auth.ClearOIDCState(w)
		writeError(w, s.logger, apierr.Internal("the session could not be opened"))
		return
	}

	s.auth.ClearOIDCState(w)
	// The destination is validated again after the cookie round trip: the
	// cookie writer drops bytes it does not accept, which can turn a path that
	// passed the first check into a protocol-relative URL.
	http.Redirect(w, r, safeReturnTo(returnTo), http.StatusFound)
}

// handleLocalLogin authenticates through the break-glass credential.
func (s *Server) handleLocalLogin(w http.ResponseWriter, r *http.Request) {
	if !s.local.Enabled() {
		writeError(w, s.logger, apierr.NotFound("local_auth_disabled",
			"the local login is not enabled on this instance"))
		return
	}

	var body localLoginRequest
	if err := decodeJSON(r, &body, maxBodyBytes); err != nil {
		writeError(w, s.logger, err)
		return
	}

	user, err := s.local.Authenticate(r.Context(), w, r, body.Username, body.Password)
	if err != nil {
		if errors.Is(err, authn.ErrLocalAuthDisabled) {
			writeError(w, s.logger, apierr.NotFound("local_auth_disabled",
				"the local login is not enabled on this instance"))
			return
		}
		writeError(w, s.logger, apierr.FromError(err))
		return
	}

	writeJSON(w, http.StatusOK, meResponse{
		Kind:        domain.KindMember.String(),
		UserID:      user.ID,
		GlobalRole:  string(domain.UserRole(user.Role)),
		DisplayName: user.DisplayName,
		IsAdmin:     user.Role == entuser.RoleADMIN,
	})
}

// handleLogout ends the current session and clears the credentials.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	principal := principalFrom(r.Context())
	if !principal.IsAnonymous() {
		if err := s.auth.RevokeSession(r.Context(), principal.SessionID); err != nil {
			writeError(w, s.logger, apierr.Internal("the session could not be ended"))
			return
		}
	}

	s.auth.ClearCredentials(w)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// handleMe reports the caller, or 401 when nobody is signed in.
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	principal := principalFrom(r.Context())
	if principal.IsAnonymous() {
		writeError(w, s.logger, apierr.Unauthorized("authentication_required",
			"you must be signed in to perform this action"))
		return
	}

	response := meResponse{
		Kind:        principal.Kind.String(),
		DisplayName: principal.DisplayName,
		IsAdmin:     principal.IsAdmin(),
	}
	if principal.IsMember() {
		response.UserID = principal.UserID
		response.GlobalRole = string(principal.GlobalRole)
	} else {
		response.GuestID = principal.GuestID
	}

	writeJSON(w, http.StatusOK, response)
}

// meResponse is the payload of the current caller endpoint.
type meResponse struct {
	// Kind is whether the caller is a member or a guest.
	Kind string `json:"kind"`
	// UserID is the member account identifier, zero for a guest.
	UserID int `json:"user_id,omitempty"`
	// GuestID is the guest identity identifier, zero for a member.
	GuestID int `json:"guest_id,omitempty"`
	// GlobalRole is the member account tier, empty for a guest.
	GlobalRole string `json:"global_role,omitempty"`
	// DisplayName is the name shown to the other participants.
	DisplayName string `json:"display_name"`
	// IsAdmin reports whether the caller holds the administrator tier.
	IsAdmin bool `json:"is_admin"`
}

// safeReturnTo validates a post-login destination, refusing anything that could
// point the browser at another origin.
//
// Only a same-origin absolute path made of printable ASCII is accepted. A
// backslash, whitespace or control character is refused outright: browsers
// treat "\" as "/" and strip tabs and newlines, and the cookie writer silently
// drops those bytes, so any of them could turn "/\/evil" into "//evil".
func safeReturnTo(candidate string) string {
	const fallback = "/"
	if candidate == "" || !strings.HasPrefix(candidate, "/") || strings.HasPrefix(candidate, "//") {
		return fallback
	}

	for index := 0; index < len(candidate); index++ {
		switch b := candidate[index]; {
		case b <= 0x20 || b >= 0x7f:
			return fallback
		case b == '\\' || b == '"' || b == ';' || b == ',' || b == '|':
			return fallback
		}
	}

	parsed, err := url.Parse(candidate)
	if err != nil || parsed.Scheme != "" || parsed.Host != "" || parsed.User != nil {
		return fallback
	}
	return candidate
}
