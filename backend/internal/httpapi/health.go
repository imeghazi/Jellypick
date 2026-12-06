package httpapi

import (
	"net/http"
	"time"

	"github.com/imeghazi/jellypick/backend/internal/apierr"
)

// healthResponse is the body of the health endpoint.
type healthResponse struct {
	// Status is "ok" when the database answers, "degraded" otherwise.
	Status string `json:"status"`
	// Database reports whether the database query succeeded.
	Database bool `json:"database"`
	// CheckedAt is the server time at which the check ran.
	CheckedAt time.Time `json:"checked_at"`
}

// versionResponse is the body of the version endpoint.
type versionResponse struct {
	// Version is the build version injected at compile time.
	Version string `json:"version"`
	// StartedAt is when the process started.
	StartedAt time.Time `json:"started_at"`
	// UptimeSeconds is how long the process has been running.
	UptimeSeconds int64 `json:"uptime_seconds"`
}

// handleHealth reports whether the API can serve requests. It runs a trivial
// query against the parties table, which proves both that the database is
// reachable and that the schema was migrated. An unreachable database yields
// 503 so an orchestrator can keep the instance out of the load balancer.
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	response := healthResponse{
		Status:    "ok",
		Database:  true,
		CheckedAt: time.Now().UTC(),
	}

	if _, err := s.client.Party.Query().Exist(r.Context()); err != nil {
		s.logger.Error("health check failed", "error", err.Error())
		response.Status = "degraded"
		response.Database = false

		writeError(w, s.logger, apierr.ServiceUnavailable("database_unavailable",
			"the database is not reachable"))
		return
	}

	if err := writeJSON(w, http.StatusOK, response); err != nil {
		s.logger.Error("writing the health response failed", "error", err.Error())
	}
}

// handleVersion reports the running build and its uptime, which lets an
// operator confirm a deployment actually rolled out.
func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	response := versionResponse{
		Version:       s.cfg.Version,
		StartedAt:     s.startedAt.UTC(),
		UptimeSeconds: int64(time.Since(s.startedAt).Seconds()),
	}

	if err := writeJSON(w, http.StatusOK, response); err != nil {
		s.logger.Error("writing the version response failed", "error", err.Error())
	}
}
