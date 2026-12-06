package config

import (
	"github.com/imeghazi/jellypick/backend/internal/buildinfo"
	"net"
	"strings"
	"testing"
	"time"
)

// validEnv returns an environment that satisfies every validation rule, so a
// test can start from a known-good state and break exactly one thing.
func validEnv(t *testing.T) {
	t.Helper()
	t.Setenv("DATABASE_DRIVER", "sqlite")
	t.Setenv("DATABASE_URL", "file:./data/test.db")
	t.Setenv("PORT", "8080")
	t.Setenv("PUBLIC_BASE_URL", "https://jellypick.example.org")
}

// TestLoadDefaults checks the values applied when no environment variable is set.
func TestLoadDefaults(t *testing.T) {
	t.Setenv("DATABASE_DRIVER", "")
	t.Setenv("DATABASE_URL", "file:./data/test.db")
	t.Setenv("PORT", "")
	t.Setenv("PUBLIC_BASE_URL", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned an unexpected error: %v", err)
	}

	if cfg.Database.Driver != DriverSQLite {
		t.Errorf("driver = %q, want %q", cfg.Database.Driver, DriverSQLite)
	}
	if cfg.Server.Port != 8080 {
		t.Errorf("port = %d, want 8080", cfg.Server.Port)
	}
	if cfg.Server.PublicBaseURL != "http://localhost:8080" {
		t.Errorf("public base url = %q, want the localhost default", cfg.Server.PublicBaseURL)
	}
	if cfg.Session.TTL != 30*24*time.Hour {
		t.Errorf("session ttl = %s, want 720h", cfg.Session.TTL)
	}
	if cfg.TMDB.Locale != "en-US" {
		t.Errorf("tmdb locale = %q, want en-US", cfg.TMDB.Locale)
	}
	if cfg.Session.CookieSecure {
		t.Error("cookie secure default = true, want false")
	}
}

// TestLoadTrimsTrailingSlash verifies the public base URL is normalised, since
// it is concatenated with paths to build invite and callback URLs.
func TestLoadTrimsTrailingSlash(t *testing.T) {
	validEnv(t)
	t.Setenv("PUBLIC_BASE_URL", "https://jellypick.example.org/")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned an unexpected error: %v", err)
	}
	if cfg.Server.PublicBaseURL != "https://jellypick.example.org" {
		t.Errorf("public base url = %q, want no trailing slash", cfg.Server.PublicBaseURL)
	}
}

// TestLoadRejectsInvalidConfiguration walks the validation rules one by one and
// asserts that each broken setting is reported with a useful message.
func TestLoadRejectsInvalidConfiguration(t *testing.T) {
	tests := []struct {
		name        string
		apply       func(t *testing.T)
		wantMessage string
	}{
		{
			name:        "unknown driver",
			apply:       func(t *testing.T) { t.Setenv("DATABASE_DRIVER", "mysql") },
			wantMessage: `DATABASE_DRIVER must be "sqlite"`,
		},
		{
			name:        "missing database url",
			apply:       func(t *testing.T) { t.Setenv("DATABASE_URL", "   ") },
			wantMessage: "DATABASE_URL is required",
		},
		{
			name:        "port out of range",
			apply:       func(t *testing.T) { t.Setenv("PORT", "70000") },
			wantMessage: "PORT must be between 1 and 65535",
		},
		{
			name:        "relative public base url",
			apply:       func(t *testing.T) { t.Setenv("PUBLIC_BASE_URL", "jellypick.example.org") },
			wantMessage: "PUBLIC_BASE_URL must be an absolute http(s) URL",
		},
		{
			name:        "non http scheme",
			apply:       func(t *testing.T) { t.Setenv("PUBLIC_BASE_URL", "ftp://jellypick.example.org") },
			wantMessage: "PUBLIC_BASE_URL must use http or https",
		},
		{
			name:        "oidc enabled without issuer",
			apply:       func(t *testing.T) { t.Setenv("OIDC_ENABLED", "true"); t.Setenv("OIDC_ISSUER_URL", "") },
			wantMessage: "OIDC_ISSUER_URL is required",
		},
		{
			name: "oidc enabled without secret",
			apply: func(t *testing.T) {
				t.Setenv("OIDC_ENABLED", "true")
				t.Setenv("OIDC_ISSUER_URL", "https://auth.example.org")
				t.Setenv("OIDC_CLIENT_ID", "jellypick")
				t.Setenv("OIDC_CLIENT_SECRET", "")
			},
			wantMessage: "OIDC_CLIENT_SECRET is required",
		},
		{
			name:        "local auth enabled without password",
			apply:       func(t *testing.T) { t.Setenv("LOCAL_AUTH_ENABLED", "true") },
			wantMessage: "LOCAL_AUTH_USERNAME and LOCAL_AUTH_PASSWORD are required",
		},
		{
			name: "local auth weak password",
			apply: func(t *testing.T) {
				t.Setenv("LOCAL_AUTH_ENABLED", "true")
				t.Setenv("LOCAL_AUTH_USERNAME", "admin")
				t.Setenv("LOCAL_AUTH_PASSWORD", "short")
			},
			wantMessage: "LOCAL_AUTH_PASSWORD must be at least 12 characters",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			validEnv(t)
			tt.apply(t)

			_, err := Load()
			if err == nil {
				t.Fatalf("Load accepted an invalid configuration, want an error containing %q", tt.wantMessage)
			}
			if !strings.Contains(err.Error(), tt.wantMessage) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), tt.wantMessage)
			}
		})
	}
}

// TestLoadReportsEveryProblemAtOnce checks that a deployment with several
// mistakes lists all of them, rather than forcing repeated restarts.
func TestLoadReportsEveryProblemAtOnce(t *testing.T) {
	validEnv(t)
	t.Setenv("DATABASE_DRIVER", "mysql")
	t.Setenv("PORT", "0")

	_, err := Load()
	if err == nil {
		t.Fatal("Load accepted an invalid configuration, want an error")
	}

	if !strings.Contains(err.Error(), "DATABASE_DRIVER") {
		t.Errorf("error %q does not mention DATABASE_DRIVER", err.Error())
	}
	if !strings.Contains(err.Error(), "PORT must be between 1 and 65535") {
		t.Errorf("error %q does not mention PORT", err.Error())
	}
}

// TestLoadAcceptsACompleteConfiguration checks that a fully specified, valid
// configuration round-trips into the struct fields.
func TestLoadAcceptsACompleteConfiguration(t *testing.T) {
	validEnv(t)
	t.Setenv("DATABASE_URL", "file:./data/complete.db")
	t.Setenv("AUTO_MIGRATE", "false")
	t.Setenv("PORT", "9090")
	t.Setenv("TRUST_PROXY", "true")
	t.Setenv("SESSION_TTL", "12h")
	t.Setenv("COOKIE_SECURE", "true")
	t.Setenv("COOKIE_DOMAIN", ".example.org")
	t.Setenv("OIDC_ENABLED", "true")
	t.Setenv("OIDC_ISSUER_URL", "https://auth.example.org")
	t.Setenv("OIDC_CLIENT_ID", "jellypick")
	t.Setenv("OIDC_CLIENT_SECRET", "s3cret")
	t.Setenv("OIDC_SCOPES", "openid,email")
	t.Setenv("OIDC_PROVIDER_NAME", "Authelia")
	t.Setenv("ADMIN_EMAILS", "ada@example.org, bob@example.org")
	t.Setenv("ADMIN_SUBJECTS", "subject-1,subject-2")
	t.Setenv("LOCAL_AUTH_ENABLED", "true")
	t.Setenv("LOCAL_AUTH_USERNAME", "breakglass")
	t.Setenv("LOCAL_AUTH_PASSWORD", "a-long-enough-password")
	t.Setenv("LOCAL_AUTH_ALLOWED_CIDRS", "10.0.0.0/8,192.168.1.5")
	t.Setenv("TMDB_API_KEY", "tmdb-key")
	t.Setenv("TMDB_LOCALE", "fr-FR")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load returned an unexpected error: %v", err)
	}

	if cfg.Database.Driver != DriverSQLite {
		t.Errorf("driver = %q, want sqlite", cfg.Database.Driver)
	}
	if cfg.Database.AutoMigrate {
		t.Error("auto migrate = true, want false")
	}
	if cfg.Server.Port != 9090 {
		t.Errorf("port = %d, want 9090", cfg.Server.Port)
	}
	if !cfg.Server.TrustProxy {
		t.Error("trust proxy = false, want true")
	}
	if cfg.Session.TTL != 12*time.Hour {
		t.Errorf("session ttl = %s, want 12h", cfg.Session.TTL)
	}
	if !cfg.Session.CookieSecure || cfg.Session.CookieDomain != ".example.org" {
		t.Errorf("cookie settings = (%v, %q), want (true, .example.org)", cfg.Session.CookieSecure, cfg.Session.CookieDomain)
	}
	if len(cfg.OIDC.Scopes) != 2 || cfg.OIDC.ProviderName != "Authelia" {
		t.Errorf("oidc scopes/name = (%v, %q), want ([openid email], Authelia)", cfg.OIDC.Scopes, cfg.OIDC.ProviderName)
	}
	if len(cfg.Admin.Emails) != 2 || cfg.Admin.Emails[0] != "ada@example.org" || cfg.Admin.Emails[1] != "bob@example.org" {
		t.Errorf("admin emails = %v, want trimmed [ada@example.org bob@example.org]", cfg.Admin.Emails)
	}
	if len(cfg.Admin.Subjects) != 2 {
		t.Errorf("admin subjects = %v, want 2 entries", cfg.Admin.Subjects)
	}
	if len(cfg.LocalAuth.AllowedCIDRs) != 2 {
		t.Fatalf("allowed CIDRs = %v, want 2 entries", cfg.LocalAuth.AllowedCIDRs)
	}
	if !cfg.LocalAuth.AllowedCIDRs[0].Contains(net.ParseIP("10.1.2.3")) {
		t.Error("10.0.0.0/8 does not contain 10.1.2.3")
	}
	if cfg.LocalAuth.AllowedCIDRs[1].IP.String() != "192.168.1.5" {
		t.Errorf("bare address CIDR = %s, want 192.168.1.5/32", cfg.LocalAuth.AllowedCIDRs[1].IP)
	}
	if cfg.TMDB.Locale != "fr-FR" || cfg.Version != buildinfo.Version {
		t.Errorf("locale/version = (%q, %q), want (fr-FR, %q)", cfg.TMDB.Locale, cfg.Version, buildinfo.Version)
	}
}

// TestEnvCIDRRejectsGarbage checks that an unparseable entry stops the start,
// since these lists guard the administrator login.
func TestEnvCIDRRejectsGarbage(t *testing.T) {
	t.Setenv("LOCAL_AUTH_ALLOWED_CIDRS", "10.0.0.0/8,not-a-network,127.0.0.1")

	if _, err := envCIDRs("LOCAL_AUTH_ALLOWED_CIDRS"); err == nil {
		t.Fatal("an unparseable entry must be reported")
	}

	t.Setenv("LOCAL_AUTH_ALLOWED_CIDRS", "10.0.0.0/8, 127.0.0.1")
	cidrs, err := envCIDRs("LOCAL_AUTH_ALLOWED_CIDRS")
	if err != nil || len(cidrs) != 2 || cidrs[0].String() != "10.0.0.0/8" {
		t.Fatalf("cidrs = %v, %v; want two entries starting with 10.0.0.0/8", cidrs, err)
	}
}

// TestLocalAuthRequiresNetworks checks that the break-glass login cannot be
// enabled without a network restriction.
func TestLocalAuthRequiresNetworks(t *testing.T) {
	t.Setenv("DATABASE_URL", "file:test.db")
	t.Setenv("LOCAL_AUTH_ENABLED", "true")
	t.Setenv("LOCAL_AUTH_USERNAME", "admin")
	t.Setenv("LOCAL_AUTH_PASSWORD", "correct-horse-battery")
	t.Setenv("LOCAL_AUTH_ALLOWED_CIDRS", "")

	if _, err := Load(); err == nil {
		t.Fatal("enabling the local login without LOCAL_AUTH_ALLOWED_CIDRS must fail")
	}

	t.Setenv("LOCAL_AUTH_ALLOWED_CIDRS", "192.168.1.0/24")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.LocalAuth.SessionTTL != 12*time.Hour {
		t.Errorf("local session ttl = %s, want 12h", cfg.LocalAuth.SessionTTL)
	}
}

// TestCookieSecureFollowsTheBaseURL checks the Secure flag defaults to on for
// an HTTPS instance and can still be overridden.
func TestCookieSecureFollowsTheBaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "file:test.db")
	t.Setenv("PUBLIC_BASE_URL", "https://jellypick.example.com")
	t.Setenv("COOKIE_SECURE", "")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !cfg.Session.CookieSecure {
		t.Error("an https base URL must default the cookies to Secure")
	}

	t.Setenv("PUBLIC_BASE_URL", "http://localhost:8080")
	if cfg, err = Load(); err != nil || cfg.Session.CookieSecure {
		t.Errorf("an http base URL must default to non-Secure cookies (err %v)", err)
	}
}
