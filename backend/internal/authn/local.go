package authn

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/imeghazi/jellypick/backend/ent"
	entlocalcredential "github.com/imeghazi/jellypick/backend/ent/localcredential"
	"github.com/imeghazi/jellypick/backend/internal/apierr"
	"github.com/imeghazi/jellypick/backend/internal/config"
)

// ErrLocalAuthDisabled reports that the break-glass login is turned off.
var ErrLocalAuthDisabled = errors.New("the local login is disabled")

// LocalAuth implements the break-glass credential login, the one mechanism that
// keeps the instance reachable when the identity provider is down.
//
// It is off unless explicitly enabled, restricted to a list of client networks
// when one is configured, and rate limited per client address. The bootstrap
// account is provisioned with the administrator tier, because the purpose of a
// break-glass account is to restore an instance that has lost its other
// administrators; the risk is accepted only while the flag is on.
type LocalAuth struct {
	service *Service
	cfg     config.LocalAuthConfig
	proxies ProxyPolicy
	now     func() time.Time

	// mu guards attempts, which is keyed by client address.
	mu       sync.Mutex
	attempts map[string][]time.Time
}

// NewLocalAuth builds the break-glass login from the configuration.
func NewLocalAuth(service *Service, cfg *config.Config) *LocalAuth {
	return &LocalAuth{
		service:  service,
		cfg:      cfg.LocalAuth,
		proxies:  ProxyPolicyFrom(cfg),
		now:      time.Now,
		attempts: make(map[string][]time.Time),
	}
}

// Enabled reports whether the break-glass login is turned on.
func (l *LocalAuth) Enabled() bool {
	return l.cfg.Enabled
}

// AllowedFrom reports whether the break-glass login may be offered to the client
// behind a request: the flag is on and the client sits on an allowed network.
func (l *LocalAuth) AllowedFrom(r *http.Request) bool {
	return l.cfg.Enabled && len(l.cfg.AllowedCIDRs) > 0 &&
		IPInNetworks(ClientIP(r, l.proxies), l.cfg.AllowedCIDRs)
}

// Username is the bootstrap account name, reported so the login page can show it.
func (l *LocalAuth) Username() string {
	return l.cfg.Username
}

// Authenticate verifies a break-glass sign-in and opens a session for it.
//
// The account is provisioned on the first successful sign-in. Failures are
// reported as API errors that do not reveal whether the username or the password
// was wrong, so the endpoint cannot be used to enumerate accounts.
func (l *LocalAuth) Authenticate(ctx context.Context, w http.ResponseWriter, r *http.Request, username, password string) (*ent.User, error) {
	if !l.cfg.Enabled {
		return nil, ErrLocalAuthDisabled
	}

	address := ClientIP(r, l.proxies)
	if len(l.cfg.AllowedCIDRs) == 0 || !IPInNetworks(address, l.cfg.AllowedCIDRs) {
		slogWarn(ctx, "local login rejected by network policy", "client_ip", address)
		return nil, apierr.Forbidden("network_not_allowed",
			"the local login is not reachable from this address")
	}

	if !l.allow(address) {
		return nil, apierr.TooManyRequests("too_many_attempts",
			"too many local login attempts; try again later")
	}

	user, err := l.verify(ctx, username, password)
	if err != nil {
		return nil, err
	}

	_, err = l.service.OpenSession(ctx, w, SessionRequest{
		UserID:    user.ID,
		IP:        address,
		UserAgent: r.UserAgent(),
		TTL:       l.cfg.SessionTTL,
	})
	if err != nil {
		return nil, err
	}
	return user, nil
}

// verify checks the submitted credentials and provisions the account when it is
// seen for the first time.
func (l *LocalAuth) verify(ctx context.Context, username, password string) (*ent.User, error) {
	invalid := apierr.Unauthorized("invalid_credentials",
		"the username or the password is incorrect")

	if subtle.ConstantTimeCompare([]byte(username), []byte(l.cfg.Username)) != 1 {
		return nil, invalid
	}
	if subtle.ConstantTimeCompare([]byte(password), []byte(l.cfg.Password)) != 1 {
		return nil, invalid
	}

	identity := Identity{
		Subject:        localSubject(username),
		DisplayName:    username,
		Local:          true,
		BootstrapAdmin: true,
	}

	user, err := l.service.ProvisionMember(ctx, identity)
	if err != nil {
		return nil, err
	}

	if err := l.recordCredential(ctx, user, password); err != nil {
		return nil, err
	}
	return user, nil
}

// recordCredential stores the hashed password of the bootstrap account and links
// it to the member account. The hash is kept so the credential can be audited
// and, later, rotated without reading the environment again.
func (l *LocalAuth) recordCredential(ctx context.Context, user *ent.User, password string) error {
	hashed, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hashing the local password: %w", err)
	}

	_, err = l.service.client.LocalCredential.Query().
		Where(entlocalcredential.UserIDEQ(user.ID)).
		Only(ctx)
	switch {
	case err == nil:
		return nil
	case !ent.IsNotFound(err):
		return fmt.Errorf("looking up the local credential: %w", err)
	}

	_, err = l.service.client.LocalCredential.Create().
		SetUsername(user.DisplayName).
		SetPasswordHash(string(hashed)).
		SetEnabled(true).
		SetUserID(user.ID).
		Save(ctx)
	if err != nil {
		return fmt.Errorf("recording the local credential: %w", err)
	}
	return nil
}

// allow reports whether a client address is still within the rate limit. Failed
// attempts are counted inside a sliding window, so a burst is rejected but a
// steady trickle is not.
func (l *LocalAuth) allow(address string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	cutoff := now.Add(-l.cfg.RateWindow)

	kept := l.attempts[address][:0]
	for _, attempt := range l.attempts[address] {
		if attempt.After(cutoff) {
			kept = append(kept, attempt)
		}
	}

	if len(kept) >= l.cfg.RateLimit {
		l.attempts[address] = kept
		return false
	}

	l.attempts[address] = append(kept, now)
	return true
}

// PruneAttempts forgets the rate limit history of addresses that have been quiet
// for longer than the window, so the map cannot grow without bound.
func (l *LocalAuth) PruneAttempts() {
	l.mu.Lock()
	defer l.mu.Unlock()

	cutoff := l.now().Add(-l.cfg.RateWindow)
	for address, attempts := range l.attempts {
		recent := false
		for _, attempt := range attempts {
			if attempt.After(cutoff) {
				recent = true
				break
			}
		}
		if !recent {
			delete(l.attempts, address)
		}
	}
}
