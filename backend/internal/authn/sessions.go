package authn

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/imeghazi/jellypick/backend/ent"
	entsession "github.com/imeghazi/jellypick/backend/ent/session"
	"github.com/imeghazi/jellypick/backend/internal/config"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// ErrNoSession reports that a request carried no usable session. It is not an
// error condition in itself: handlers decide whether an anonymous caller may
// proceed.
var ErrNoSession = errors.New("no active session")

// Service authenticates requests and owns the session lifecycle. Members and
// guests are authenticated the same way, which makes revocation immediate and
// identical for both.
type Service struct {
	client  *ent.Client
	cookies cookiePolicy
	// admin holds the bootstrap administrator lists, used when provisioning an
	// account for the first time.
	admin struct {
		emails   []string
		subjects []string
	}
	// proxies resolves the client address behind a reverse proxy.
	proxies ProxyPolicy
	// local holds the break-glass policy applied to every local-account session,
	// not just at sign-in.
	local struct {
		enabled  bool
		networks []*net.IPNet
		ttl      time.Duration
	}
	// now is injectable so tests can exercise expiry without sleeping.
	now func() time.Time
}

// NewService builds an authentication service over the given client and
// configuration.
func NewService(client *ent.Client, cfg *config.Config) *Service {
	service := &Service{
		client:  client,
		cookies: newCookiePolicy(cfg),
		now:     time.Now,
	}
	service.admin.emails = cfg.Admin.Emails
	service.admin.subjects = cfg.Admin.Subjects
	service.proxies = ProxyPolicyFrom(cfg)
	service.local.enabled = cfg.LocalAuth.Enabled
	service.local.networks = cfg.LocalAuth.AllowedCIDRs
	service.local.ttl = cfg.LocalAuth.SessionTTL
	return service
}

// SessionRequest describes a session to open, along with the client metadata
// recorded for auditing.
type SessionRequest struct {
	// UserID is the member account to authenticate, zero for a guest.
	UserID int
	// GuestID is the guest identity to authenticate, zero for a member.
	GuestID int
	// IP is the client address, recorded for auditing.
	IP string
	// UserAgent is the client user agent, recorded for auditing.
	UserAgent string
	// TTL overrides the configured session lifetime when positive.
	TTL time.Duration
}

// OpenSession creates a session and writes the cookie carrying its plaintext
// token. It returns the session row so callers can report the expiry.
//
// Exactly one of UserID and GuestID must be set. The plaintext token is never
// persisted: only its SHA-256 digest is stored.
func (s *Service) OpenSession(ctx context.Context, w http.ResponseWriter, req SessionRequest) (*ent.Session, error) {
	if (req.UserID == 0) == (req.GuestID == 0) {
		return nil, fmt.Errorf("a session must belong to either a member or a guest")
	}

	plaintext, hash, err := NewToken()
	if err != nil {
		return nil, err
	}

	ttl := s.cookies.sessionTTL
	if req.TTL > 0 {
		ttl = req.TTL
	}

	now := s.now()
	builder := s.client.Session.Create().
		SetTokenHash(hash).
		SetExpiresAt(now.Add(ttl)).
		SetIP(req.IP).
		SetUserAgent(req.UserAgent)

	if req.UserID != 0 {
		builder.SetUserID(req.UserID)
	} else {
		builder.SetGuestID(req.GuestID)
	}

	session, err := builder.Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating the session: %w", err)
	}

	s.cookies.setSessionFor(w, plaintext, ttl)
	return session, nil
}

// Authenticate resolves the caller behind a request from its session cookie.
//
// It returns the anonymous principal and no error when the cookie is absent,
// unknown or expired, because those are ordinary unauthenticated requests. A
// database failure is reported as an error so the caller can answer 500 instead
// of silently downgrading to anonymous.
func (s *Service) Authenticate(ctx context.Context, r *http.Request) (Principal, error) {
	cookie, err := r.Cookie(s.cookies.session)
	if err != nil || cookie.Value == "" {
		return anonymousPrincipal(), nil
	}

	session, err := s.client.Session.Query().
		Where(entsession.TokenHash(HashToken(cookie.Value))).
		Only(ctx)
	if err != nil {
		if ent.IsNotFound(err) {
			return anonymousPrincipal(), nil
		}
		return anonymousPrincipal(), fmt.Errorf("reading the session: %w", err)
	}

	now := s.now()
	if !session.ExpiresAt.After(now) {
		return anonymousPrincipal(), nil
	}

	principal, err := s.principalFor(ctx, session)
	if err != nil {
		return anonymousPrincipal(), err
	}
	principal.SessionID = session.ID

	if principal.Local {
		// The break-glass account only works while the flag is on and only from
		// the allowed networks, on every request: a session opened on the home
		// network is useless if its cookie is replayed from anywhere else. Its
		// expiry does not slide either.
		if !s.local.enabled || !IPInNetworks(ClientIP(r, s.proxies), s.local.networks) || len(s.local.networks) == 0 {
			return anonymousPrincipal(), nil
		}
		return principal, nil
	}

	s.touch(ctx, session, now)
	return principal, nil
}

// principalFor resolves the identity a session points at. A session whose
// member or guest no longer exists is treated as anonymous, so deleting an
// account revokes its sessions without a second step.
func (s *Service) principalFor(ctx context.Context, session *ent.Session) (Principal, error) {
	if session.UserID != 0 {
		user, err := s.client.User.Get(ctx, session.UserID)
		if err != nil {
			if ent.IsNotFound(err) {
				return anonymousPrincipal(), nil
			}
			return anonymousPrincipal(), fmt.Errorf("reading the member account: %w", err)
		}
		return Principal{
			Kind:        domain.KindMember,
			UserID:      user.ID,
			GlobalRole:  domain.UserRole(user.Role),
			DisplayName: user.DisplayName,
			Local:       user.Local,
		}, nil
	}

	guest, err := s.client.GuestIdentity.Get(ctx, session.GuestID)
	if err != nil {
		if ent.IsNotFound(err) {
			return anonymousPrincipal(), nil
		}
		return anonymousPrincipal(), fmt.Errorf("reading the guest identity: %w", err)
	}
	return Principal{
		Kind:        domain.KindGuest,
		GuestID:     guest.ID,
		DisplayName: guest.DisplayName,
	}, nil
}

// touch slides the session expiry forward and records the last activity. The
// expiry is only rewritten once less than half the lifetime remains, so a busy
// session does not write on every request.
func (s *Service) touch(ctx context.Context, session *ent.Session, now time.Time) {
	half := s.cookies.sessionTTL / 2
	if session.ExpiresAt.Sub(now) > half {
		return
	}

	_, err := session.Update().
		SetExpiresAt(now.Add(s.cookies.sessionTTL)).
		SetLastSeenAt(now).
		Save(ctx)
	if err != nil {
		// Sliding the expiry is best effort: the request is already authenticated,
		// so a failed write must not reject it.
		slog.WarnContext(ctx, "sliding the session expiry failed", "session_id", session.ID, "error", err)
	}
}

// RevokeSession ends a single session. Revoking an already revoked session is
// not an error, which keeps logout idempotent.
func (s *Service) RevokeSession(ctx context.Context, sessionID int) error {
	_, err := s.client.Session.Delete().
		Where(entsession.ID(sessionID)).
		Exec(ctx)
	if err != nil {
		return fmt.Errorf("revoking the session: %w", err)
	}
	return nil
}

// RevokeAllForUser ends every session belonging to a member account, which is
// how an administrator signs a member out everywhere.
func (s *Service) RevokeAllForUser(ctx context.Context, userID int) (int, error) {
	deleted, err := s.client.Session.Delete().
		Where(entsession.UserIDEQ(userID)).
		Exec(ctx)
	if err != nil {
		return 0, fmt.Errorf("revoking the member sessions: %w", err)
	}
	return deleted, nil
}

// RevokeAllForGuest ends every session belonging to a guest identity and
// invalidates its recovery code, which is how an administrator removes a guest.
//
// Deleting the sessions alone is not enough: the recovery code opens a new
// session on demand, so it is replaced by the hash of a random value nobody
// holds. Both changes are made in one transaction so a failure cannot leave the
// guest signed out but still able to come back.
func (s *Service) RevokeAllForGuest(ctx context.Context, guestID int) (int, error) {
	_, unusable, err := NewToken()
	if err != nil {
		return 0, err
	}

	tx, err := s.client.Tx(ctx)
	if err != nil {
		return 0, fmt.Errorf("beginning the guest revocation: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	deleted, err := tx.Session.Delete().
		Where(entsession.GuestIDEQ(guestID)).
		Exec(ctx)
	if err != nil {
		return 0, fmt.Errorf("revoking the guest sessions: %w", err)
	}

	if err := tx.GuestIdentity.UpdateOneID(guestID).
		SetRecoveryCodeHash(unusable).
		Exec(ctx); err != nil {
		return 0, fmt.Errorf("invalidating the guest recovery code: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("committing the guest revocation: %w", err)
	}
	return deleted, nil
}

// PurgeExpired deletes sessions past their expiry and reports how many were
// removed. It runs at startup so a restart does not leave dead rows behind.
func (s *Service) PurgeExpired(ctx context.Context) (int, error) {
	deleted, err := s.client.Session.Delete().
		Where(entsession.ExpiresAtLTE(s.now())).
		Exec(ctx)
	if err != nil {
		return 0, fmt.Errorf("purging the expired sessions: %w", err)
	}
	return deleted, nil
}

// ClearCredentials removes every cookie the package sets, used by logout.
func (s *Service) ClearCredentials(w http.ResponseWriter) {
	s.cookies.clearSession(w)
	s.cookies.clearCSRF(w)
	s.cookies.clearOIDCState(w)
}

// SetDeviceCookie writes the guest device cookie, which marks the browser a
// guest joined from. It is not a credential: losing a session still requires the
// recovery code, so revoking a guest really does end their access.
func (s *Service) SetDeviceCookie(w http.ResponseWriter, token string) {
	s.cookies.setDevice(w, token)
}

// ClearDeviceCookie expires the guest device cookie.
func (s *Service) ClearDeviceCookie(w http.ResponseWriter) {
	s.cookies.clearDevice(w)
}

// ReadDeviceToken returns the token carried by the guest device cookie, reporting
// false when the browser holds none.
func (s *Service) ReadDeviceToken(r *http.Request) (string, bool) {
	cookie, err := r.Cookie(s.cookies.device)
	if err != nil || cookie.Value == "" {
		return "", false
	}
	return cookie.Value, true
}

// SetOIDCState writes the short-lived cookie binding an authorization request to
// the browser that started it.
func (s *Service) SetOIDCState(w http.ResponseWriter, value string) {
	s.cookies.setOIDCState(w, value)
}

// ClearOIDCState expires the state cookie once the callback has been handled.
func (s *Service) ClearOIDCState(w http.ResponseWriter) {
	s.cookies.clearOIDCState(w)
}
