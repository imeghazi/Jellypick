// Package httpapi exposes the Jellypick REST API and serves the compiled
// single page application from the same origin.
package httpapi

import (
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"

	"github.com/imeghazi/jellypick/backend/internal/admin"
	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/authn"
	"github.com/imeghazi/jellypick/backend/internal/config"
	"github.com/imeghazi/jellypick/backend/internal/guest"
	"github.com/imeghazi/jellypick/backend/internal/party"
	"github.com/imeghazi/jellypick/backend/internal/proposal"
	"github.com/imeghazi/jellypick/backend/internal/tmdb"
	"github.com/imeghazi/jellypick/backend/internal/voting"
)

const (
	// apiPrefix is the path prefix shared by every API route.
	apiPrefix = "/api/v1"
	// maxBodyBytes is the largest request body accepted, generous enough for a
	// ranking of every proposal in a party.
	maxBodyBytes = 1 << 20
)

// Server holds the dependencies shared by all HTTP handlers.
type Server struct {
	// cfg is the validated runtime configuration.
	cfg *config.Config
	// client is the database client.
	client *ent.Client
	// logger receives structured request and error logs.
	logger *slog.Logger
	// auth resolves callers and owns the session lifecycle.
	auth *authn.Service
	// oidc is the identity provider client, nil when the provider is disabled.
	oidc *authn.OIDCClient
	// local is the break-glass credential login.
	local *authn.LocalAuth
	// parties reads and writes the party tables.
	parties *party.Service
	// guests admits non-member participants and re-opens their sessions.
	guests *guest.Service
	// proposals reads and writes the movies a party is deciding on.
	proposals *proposal.Service
	// voting runs the veto and ranking stages and computes the outcome.
	voting *voting.Service
	// admin oversees every party, member account and session.
	admin *admin.Service
	// tmdb proxies the movie metadata provider.
	tmdb *tmdb.Client
	// spa serves the compiled single page application, nil when the build did not
	// carry one and only the API is reachable.
	spa *spaHandler
	// mux holds the registered routes.
	mux *http.ServeMux
	// startedAt is the process start time, reported by the version endpoint.
	startedAt time.Time
}

// New builds a server from its dependencies and registers every route.
//
// The authentication dependencies are supplied by the caller so the composition
// root stays in one place: main resolves the configuration, opens the database
// and builds the credential mechanisms before handing them over.
func New(cfg *config.Config, client *ent.Client, logger *slog.Logger,
	auth *authn.Service, oidc *authn.OIDCClient, local *authn.LocalAuth,
	spaFiles fs.FS) (*Server, error) {
	s := &Server{
		cfg:       cfg,
		client:    client,
		logger:    logger,
		auth:      auth,
		oidc:      oidc,
		local:     local,
		parties:   party.New(client, logger),
		guests:    guest.New(client, auth, authn.ProxyPolicyFrom(cfg), logger),
		proposals: proposal.New(client, logger),
		voting:    voting.New(client, logger),
		admin:     admin.New(client, auth, logger),
		tmdb:      tmdb.NewClient(cfg.TMDB, nil, logger),
		mux:       http.NewServeMux(),
		startedAt: time.Now(),
	}

	if spaFiles != nil {
		spa, spaErr := newSPAHandler(spaFiles, logger)
		if spaErr != nil {
			return nil, spaErr
		}
		s.spa = spa
	} else {
		logger.Warn("the interface is not embedded, only the API is served")
	}

	s.registerRoutes()
	return s, nil
}

// Handler returns the HTTP handler, wrapped with the middleware every route
// needs: panic recovery, request logging, the CSRF cookie and the session lookup.
//
// The session is resolved on every request, including the public ones, so a route
// can read the caller from the context without remembering to add a middleware.
func (s *Server) Handler() http.Handler {
	return s.recoverPanics(s.logRequests(s.securityHeaders(s.csrfCookie(s.authenticate(s.mux)))))
}

// registerRoutes attaches every endpoint to the mux.
func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET "+apiPrefix+"/health", s.handleHealth)
	s.mux.HandleFunc("GET "+apiPrefix+"/version", s.handleVersion)

	// Authentication. The provider routes are exempt from the CSRF check because
	// they establish a session rather than act on one.
	s.mux.HandleFunc("GET "+apiPrefix+"/auth/config", s.handleAuthConfig)
	s.mux.HandleFunc("GET "+apiPrefix+"/auth/oidc/login", s.handleOIDCLogin)
	s.mux.HandleFunc("GET "+apiPrefix+"/auth/oidc/callback", s.handleOIDCCallback)
	s.mux.Handle("POST "+apiPrefix+"/auth/local/login", s.requireCSRF(http.HandlerFunc(s.handleLocalLogin)))
	s.mux.Handle("POST "+apiPrefix+"/auth/logout", s.requireCSRF(s.requireAuth(http.HandlerFunc(s.handleLogout))))
	s.mux.Handle("GET "+apiPrefix+"/me", s.authenticate(http.HandlerFunc(s.handleMe)))

	// Parties. Creating and configuring a party changes state, so those routes
	// carry the CSRF check as well.
	s.mux.Handle("POST "+apiPrefix+"/parties", s.requireAuth(s.requireCSRF(http.HandlerFunc(s.handleCreateParty))))
	s.mux.Handle("GET "+apiPrefix+"/parties", s.requireAuth(http.HandlerFunc(s.handleListParties)))
	s.mux.Handle("GET "+apiPrefix+"/parties/{id}", s.requireAuth(http.HandlerFunc(s.handleGetParty)))
	s.mux.Handle("PATCH "+apiPrefix+"/parties/{id}", s.requireAuth(s.requireCSRF(http.HandlerFunc(s.handleUpdateParty))))
	s.mux.Handle("POST "+apiPrefix+"/parties/{id}/advance", s.requireAuth(s.requireCSRF(http.HandlerFunc(s.handleAdvanceParty))))
	s.mux.Handle("POST "+apiPrefix+"/parties/{id}/invite/rotate", s.requireAuth(s.requireCSRF(http.HandlerFunc(s.handleRotateInvite))))
	s.mux.Handle("POST "+apiPrefix+"/parties/{id}/invite/toggle", s.requireAuth(s.requireCSRF(http.HandlerFunc(s.handleToggleInvite))))

	// Joining is the one state-changing route an anonymous caller may reach: an
	// invite link is the credential, and the double-submit token still applies.
	s.mux.Handle("POST "+apiPrefix+"/parties/{id}/join", s.requireCSRF(http.HandlerFunc(s.handleJoinParty)))
	s.mux.Handle("POST "+apiPrefix+"/guests/recover", s.requireCSRF(http.HandlerFunc(s.handleRecoverGuest)))

	// Proposals and the provider proxy: the movie search is behind the session
	// so the instance cannot be used as an open relay to a metered API.
	s.mux.Handle("GET "+apiPrefix+"/parties/{id}/proposals", s.requireAuth(http.HandlerFunc(s.handleListProposals)))
	s.mux.Handle("POST "+apiPrefix+"/parties/{id}/proposals", s.requireAuth(s.requireCSRF(http.HandlerFunc(s.handlePropose))))
	s.mux.Handle("DELETE "+apiPrefix+"/parties/{id}/proposals/{proposalID}", s.requireAuth(s.requireCSRF(http.HandlerFunc(s.handleWithdrawProposal))))
	s.mux.Handle("GET "+apiPrefix+"/parties/{id}/vetoes", s.requireAuth(http.HandlerFunc(s.handleListVetoes)))
	s.mux.Handle("POST "+apiPrefix+"/parties/{id}/vetoes", s.requireAuth(s.requireCSRF(http.HandlerFunc(s.handleCastVeto))))
	s.mux.Handle("PUT "+apiPrefix+"/parties/{id}/ballot", s.requireAuth(s.requireCSRF(http.HandlerFunc(s.handleCastBallot))))
	s.mux.Handle("GET "+apiPrefix+"/parties/{id}/ballot", s.requireAuth(http.HandlerFunc(s.handleMyBallot)))
	s.mux.Handle("GET "+apiPrefix+"/parties/{id}/ballots", s.requireAuth(http.HandlerFunc(s.handleListBallots)))
	s.mux.Handle("GET "+apiPrefix+"/parties/{id}/results", s.requireAuth(http.HandlerFunc(s.handleResults)))
	s.mux.Handle("GET "+apiPrefix+"/tmdb/search", s.requireAuth(http.HandlerFunc(s.handleTMDBSearch)))
	s.mux.Handle("GET "+apiPrefix+"/tmdb/movies/{tmdbID}", s.requireAuth(http.HandlerFunc(s.handleTMDBDetails)))

	// Oversight. Every route here needs the admin tier, which the service checks,
	// so the middleware only has to establish who is calling. The state-changing
	// ones carry the CSRF check as well.
	s.mux.Handle("GET "+apiPrefix+"/admin/parties", s.requireAuth(http.HandlerFunc(s.handleAdminListParties)))
	s.mux.Handle("GET "+apiPrefix+"/admin/parties/{id}", s.requireAuth(http.HandlerFunc(s.handleAdminGetParty)))
	s.mux.Handle("GET "+apiPrefix+"/admin/users", s.requireAuth(http.HandlerFunc(s.handleAdminListUsers)))
	s.mux.Handle("PATCH "+apiPrefix+"/admin/users/{id}", s.requireAuth(s.requireCSRF(http.HandlerFunc(s.handleAdminUpdateUser))))
	s.mux.Handle("GET "+apiPrefix+"/admin/sessions", s.requireAuth(http.HandlerFunc(s.handleAdminListSessions)))
	s.mux.Handle("DELETE "+apiPrefix+"/admin/sessions/{id}", s.requireAuth(s.requireCSRF(http.HandlerFunc(s.handleAdminRevokeSession))))
	s.mux.Handle("DELETE "+apiPrefix+"/admin/users/{id}/sessions", s.requireAuth(s.requireCSRF(http.HandlerFunc(s.handleAdminRevokeUserSessions))))
	s.mux.Handle("DELETE "+apiPrefix+"/admin/guests/{id}/sessions", s.requireAuth(s.requireCSRF(http.HandlerFunc(s.handleAdminRevokeGuestSessions))))

	// The catch-all keeps unknown API paths on the JSON error envelope instead of
	// the mux plain text 404, and hands every browser path to the embedded
	// single page application.
	s.mux.HandleFunc("/", s.handleFallback)
}

// handleFallback answers a path no route matched: the JSON error envelope for
// the API, and the embedded single page application for a browser path.
func (s *Server) handleFallback(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == apiPrefix || strings.HasPrefix(r.URL.Path, apiPrefix+"/") {
		writeError(w, s.logger, apierr.NotFound("route_not_found",
			"no route matches the requested path"))
		return
	}

	if s.spa == nil {
		writeError(w, s.logger, apierr.NotFound("interface_not_embedded",
			"this build carries no interface, only the API is served"))
		return
	}

	s.spa.ServeHTTP(w, r)
}

// recoverPanics turns a panic in a handler into a 500 response instead of
// crashing the process, and logs the stack trace for diagnosis.
func (s *Server) recoverPanics(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				s.logger.Error("panic while serving a request",
					"panic", recovered,
					"method", r.Method,
					"path", r.URL.Path)
				writeError(w, s.logger, apierr.Internal("the server failed to handle the request"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// logRequests records one structured line per request with its duration.
func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}

		next.ServeHTTP(recorder, r)

		s.logger.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration_ms", time.Since(started).Milliseconds(),
			"remote", r.RemoteAddr)
	})
}

// statusRecorder captures the status code written by a handler so it can be logged.
type statusRecorder struct {
	http.ResponseWriter
	// status is the last status code written, defaulting to 200.
	status int
	// wroteHeader records whether WriteHeader was called explicitly.
	wroteHeader bool
}

// WriteHeader records the status code and forwards it to the wrapped writer.
func (r *statusRecorder) WriteHeader(status int) {
	if !r.wroteHeader {
		r.status = status
		r.wroteHeader = true
	}
	r.ResponseWriter.WriteHeader(status)
}

// Write forwards the body and implies a 200 status when none was set.
func (r *statusRecorder) Write(payload []byte) (int, error) {
	if !r.wroteHeader {
		r.wroteHeader = true
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(payload)
}
