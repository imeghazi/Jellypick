// Package config loads and validates the runtime configuration of the
// Jellypick API from environment variables.
package config

import (
	"errors"
	"fmt"
	"github.com/imeghazi/jellypick/backend/internal/buildinfo"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// DatabaseDriver identifies the SQL dialect in use.
type DatabaseDriver string

// DriverSQLite selects the embedded SQLite database file. It is the only
// driver enabled in this build; PostgreSQL support is planned but not wired up,
// so the rest of the code stays dialect agnostic where possible.
const (
	// DriverSQLite selects an embedded SQLite database file.
	DriverSQLite DatabaseDriver = "sqlite"
)

// Config is the fully resolved and validated runtime configuration.
type Config struct {
	// Database holds the connection settings.
	Database DatabaseConfig
	// Server holds the HTTP listener settings.
	Server ServerConfig
	// Session holds the session and cookie settings.
	Session SessionConfig
	// OIDC holds the identity provider settings.
	OIDC OIDCConfig
	// Admin holds the first-run administrator bootstrap settings.
	Admin AdminConfig
	// LocalAuth holds the break-glass credential settings.
	LocalAuth LocalAuthConfig
	// TMDB holds the movie metadata provider settings.
	TMDB TMDBConfig
	// LogLevel is the minimum severity emitted by the structured logger.
	LogLevel string
	// Version is the build version, injected through -ldflags at compile time.
	Version string
}

// DatabaseConfig describes how to reach the database.
type DatabaseConfig struct {
	// Driver selects the SQL dialect.
	Driver DatabaseDriver
	// URL is the connection string: a file path for SQLite, a DSN for PostgreSQL.
	URL string
	// AutoMigrate creates or updates the schema at startup.
	AutoMigrate bool
}

// ServerConfig describes the HTTP listener.
type ServerConfig struct {
	// Port is the TCP port to listen on.
	Port int
	// PublicBaseURL is the externally reachable origin, without a trailing slash.
	// It is used to build absolute invite links and OIDC callback URLs.
	PublicBaseURL string
	// TrustProxy enables the use of X-Forwarded-For and X-Forwarded-Proto.
	TrustProxy bool
	// TrustedProxies lists the reverse proxy networks. When set, forwarding
	// headers are only honoured from a peer inside it and those hops are skipped
	// when resolving the client address. Empty means the direct peer is the only
	// proxy, which suits a single reverse proxy in front of the service.
	TrustedProxies []*net.IPNet
}

// SessionConfig describes authentication sessions and their cookie.
type SessionConfig struct {
	// TTL is how long a session stays valid without activity.
	TTL time.Duration
	// CookieName is the name of the session cookie.
	CookieName string
	// CookieSecure marks the cookie as Secure, which requires HTTPS.
	CookieSecure bool
	// CookieDomain optionally pins the cookie to a domain.
	CookieDomain string
}

// OIDCConfig describes the OpenID Connect provider.
type OIDCConfig struct {
	// Enabled turns the provider on. When false the login routes do not exist.
	Enabled bool
	// IssuerURL is the provider base URL, used for discovery.
	IssuerURL string
	// ClientID is the registered client identifier.
	ClientID string
	// ClientSecret is the registered client secret.
	ClientSecret string
	// Scopes are the requested OAuth scopes.
	Scopes []string
	// ProviderName is the label shown on the login button.
	ProviderName string
}

// AdminConfig lists the identities granted the administrator role on first
// provisioning. It only ever promotes, never demotes.
type AdminConfig struct {
	// Emails are the provider email addresses to promote.
	Emails []string
	// Subjects are the provider subject identifiers to promote.
	Subjects []string
}

// LocalAuthConfig describes the break-glass credential login.
type LocalAuthConfig struct {
	// Enabled turns the local login on. It is off by default.
	Enabled bool
	// Username is the bootstrap account name.
	Username string
	// Password is the bootstrap account password.
	Password string
	// AllowedCIDRs restricts the local login to these client networks.
	AllowedCIDRs []*net.IPNet
	// RateLimit is the maximum number of login attempts per window.
	RateLimit int
	// SessionTTL is how long a break-glass session lasts. It does not slide,
	// because the account is meant for recovery, not everyday use.
	SessionTTL time.Duration
	// RateWindow is the sliding window for the rate limit.
	RateWindow time.Duration
}

// TMDBConfig describes the movie metadata provider.
type TMDBConfig struct {
	// APIKey authenticates requests to TMDB. When empty the proxy reports
	// "not configured" instead of failing at startup.
	APIKey string
	// Locale is the BCP 47 language tag requested from TMDB.
	Locale string
	// ImageBase is the prefix used to build poster URLs.
	ImageBase string
}

// Load reads the configuration from the process environment and validates it.
// It returns a joined error listing every problem found, so a misconfigured
// deployment reports all of its mistakes at once instead of one at a time.
func Load() (*Config, error) {
	cfg := &Config{
		Database: DatabaseConfig{
			Driver:      DatabaseDriver(strings.ToLower(strings.TrimSpace(env("DATABASE_DRIVER", string(DriverSQLite))))),
			URL:         strings.TrimSpace(env("DATABASE_URL", "")),
			AutoMigrate: envBool("AUTO_MIGRATE", true),
		},
		Server: ServerConfig{
			Port:          envInt("PORT", 8080),
			PublicBaseURL: strings.TrimRight(strings.TrimSpace(env("PUBLIC_BASE_URL", "http://localhost:8080")), "/"),
			TrustProxy:    envBool("TRUST_PROXY", false),
		},
		Session: SessionConfig{
			TTL:        envDuration("SESSION_TTL", 30*24*time.Hour),
			CookieName: strings.TrimSpace(env("COOKIE_NAME", "jellypick_session")),
			// Secure by default when the instance is reached over HTTPS, so a
			// deployment cannot forget it; an explicit value still wins.
			CookieSecure: envBool("COOKIE_SECURE", strings.HasPrefix(strings.ToLower(strings.TrimSpace(env("PUBLIC_BASE_URL", ""))), "https://")),
			CookieDomain: strings.TrimSpace(env("COOKIE_DOMAIN", "")),
		},
		OIDC: OIDCConfig{
			Enabled:      envBool("OIDC_ENABLED", false),
			IssuerURL:    strings.TrimSpace(env("OIDC_ISSUER_URL", "")),
			ClientID:     strings.TrimSpace(env("OIDC_CLIENT_ID", "")),
			ClientSecret: strings.TrimSpace(env("OIDC_CLIENT_SECRET", "")),
			Scopes:       envList("OIDC_SCOPES", []string{"openid", "profile", "email"}),
			ProviderName: strings.TrimSpace(env("OIDC_PROVIDER_NAME", "Single sign-on")),
		},
		Admin: AdminConfig{
			Emails:   envList("ADMIN_EMAILS", nil),
			Subjects: envList("ADMIN_SUBJECTS", nil),
		},
		LocalAuth: LocalAuthConfig{
			Enabled:      envBool("LOCAL_AUTH_ENABLED", false),
			Username:     strings.TrimSpace(env("LOCAL_AUTH_USERNAME", "")),
			Password:     strings.TrimSpace(env("LOCAL_AUTH_PASSWORD", "")),
			AllowedCIDRs: nil,
			RateLimit:    envInt("LOCAL_AUTH_RATE_LIMIT", 10),
			RateWindow:   envDuration("LOCAL_AUTH_RATE_WINDOW", 15*time.Minute),
			SessionTTL:   envDuration("LOCAL_AUTH_SESSION_TTL", 12*time.Hour),
		},
		TMDB: TMDBConfig{
			APIKey:    strings.TrimSpace(env("TMDB_API_KEY", "")),
			Locale:    strings.TrimSpace(env("TMDB_LOCALE", "en-US")),
			ImageBase: strings.TrimSpace(env("TMDB_IMAGE_BASE", "https://image.tmdb.org/t/p/w500")),
		},
		LogLevel: strings.ToLower(strings.TrimSpace(env("LOG_LEVEL", "info"))),
		Version:  buildinfo.Version,
	}

	var cidrErrs []error
	var err error
	if cfg.Server.TrustedProxies, err = envCIDRs("TRUSTED_PROXIES"); err != nil {
		cidrErrs = append(cidrErrs, err)
	}
	if cfg.LocalAuth.AllowedCIDRs, err = envCIDRs("LOCAL_AUTH_ALLOWED_CIDRS"); err != nil {
		cidrErrs = append(cidrErrs, err)
	}
	if len(cidrErrs) > 0 {
		return nil, errors.Join(cidrErrs...)
	}

	if err := cfg.validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

// validate reports every configuration problem found.
func (c *Config) validate() error {
	var errs []error

	switch c.Database.Driver {
	case DriverSQLite:
	default:
		errs = append(errs, fmt.Errorf("DATABASE_DRIVER must be %q, got %q (PostgreSQL is not enabled in this build)",
			DriverSQLite, c.Database.Driver))
	}

	if c.Database.URL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}

	if c.Server.Port < 1 || c.Server.Port > 65535 {
		errs = append(errs, fmt.Errorf("PORT must be between 1 and 65535, got %d", c.Server.Port))
	}

	baseURL, err := url.Parse(c.Server.PublicBaseURL)
	if err != nil || baseURL.Scheme == "" || baseURL.Host == "" {
		errs = append(errs, fmt.Errorf("PUBLIC_BASE_URL must be an absolute http(s) URL, got %q", c.Server.PublicBaseURL))
	} else if baseURL.Scheme != "http" && baseURL.Scheme != "https" {
		errs = append(errs, fmt.Errorf("PUBLIC_BASE_URL must use http or https, got %q", baseURL.Scheme))
	}

	if c.Session.TTL <= 0 {
		errs = append(errs, fmt.Errorf("SESSION_TTL must be positive, got %s", c.Session.TTL))
	}
	if c.Session.CookieName == "" {
		errs = append(errs, errors.New("COOKIE_NAME must not be empty"))
	}

	if c.OIDC.Enabled {
		if c.OIDC.IssuerURL == "" {
			errs = append(errs, errors.New("OIDC_ISSUER_URL is required when OIDC_ENABLED is true"))
		}
		if c.OIDC.ClientID == "" {
			errs = append(errs, errors.New("OIDC_CLIENT_ID is required when OIDC_ENABLED is true"))
		}
		if c.OIDC.ClientSecret == "" {
			errs = append(errs, errors.New("OIDC_CLIENT_SECRET is required when OIDC_ENABLED is true"))
		}
		if len(c.OIDC.Scopes) == 0 {
			errs = append(errs, errors.New("OIDC_SCOPES must contain at least one scope"))
		}
	}

	if c.LocalAuth.Enabled {
		if c.LocalAuth.Username == "" || c.LocalAuth.Password == "" {
			errs = append(errs, errors.New("LOCAL_AUTH_USERNAME and LOCAL_AUTH_PASSWORD are required when LOCAL_AUTH_ENABLED is true"))
		}
		if len(c.LocalAuth.Password) < 12 {
			errs = append(errs, errors.New("LOCAL_AUTH_PASSWORD must be at least 12 characters"))
		}
		// The break-glass account holds the administrator tier, so it must never
		// be reachable from everywhere: an explicit network list is required.
		if len(c.LocalAuth.AllowedCIDRs) == 0 {
			errs = append(errs, errors.New("LOCAL_AUTH_ALLOWED_CIDRS is required when LOCAL_AUTH_ENABLED is true "+
				"(for example 192.168.1.0/24 for the home network)"))
		}
		if c.LocalAuth.RateLimit < 1 {
			errs = append(errs, errors.New("LOCAL_AUTH_RATE_LIMIT must be at least 1"))
		}
		if c.LocalAuth.RateWindow <= 0 {
			errs = append(errs, errors.New("LOCAL_AUTH_RATE_WINDOW must be positive"))
		}
		if c.LocalAuth.SessionTTL <= 0 {
			errs = append(errs, errors.New("LOCAL_AUTH_SESSION_TTL must be positive"))
		}
	}

	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}

// env returns the named environment variable, or fallback when it is unset or blank.
func env(name, fallback string) string {
	if v, ok := os.LookupEnv(name); ok && strings.TrimSpace(v) != "" {
		return v
	}
	return fallback
}

// envBool parses a boolean environment variable, falling back when unset or invalid.
func envBool(name string, fallback bool) bool {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return fallback
	}
	return parsed
}

// envInt parses an integer environment variable, falling back when unset or invalid.
func envInt(name string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return parsed
}

// envDuration parses a Go duration environment variable, falling back when unset or invalid.
func envDuration(name string, fallback time.Duration) time.Duration {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(raw)
	if err != nil {
		return fallback
	}
	return parsed
}

// envList splits a comma separated environment variable into trimmed entries.
func envList(name string, fallback []string) []string {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return fallback
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}

// envCIDRs parses a comma separated list of IP networks or addresses. A single
// address becomes a host network. An entry that cannot be parsed is an error,
// because these lists guard who can reach the administrator login.
func envCIDRs(name string) ([]*net.IPNet, error) {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return nil, nil
	}
	var out []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		trimmed := strings.TrimSpace(part)
		if trimmed == "" {
			continue
		}
		if _, network, err := net.ParseCIDR(trimmed); err == nil {
			out = append(out, network)
			continue
		}
		ip := net.ParseIP(trimmed)
		if ip == nil {
			// A typo in a network restriction must stop the start rather than
			// silently widen or narrow who can reach the protected route.
			return nil, fmt.Errorf("%s: %q is neither an address nor a CIDR network", name, trimmed)
		}
		if ip.To4() != nil {
			out = append(out, &net.IPNet{IP: ip.To4(), Mask: net.CIDRMask(32, 32)})
		} else {
			out = append(out, &net.IPNet{IP: ip, Mask: net.CIDRMask(128, 128)})
		}
	}
	return out, nil
}
