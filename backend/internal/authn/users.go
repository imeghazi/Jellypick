package authn

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/imeghazi/jellypick/backend/ent"
	entuser "github.com/imeghazi/jellypick/backend/ent/user"
	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// maxDisplayName is the longest name the users table accepts.
const maxDisplayName = 120

// Identity is a provider assertion about a person, reduced to what the members
// table stores. Both the OIDC and the local login produce one.
type Identity struct {
	// Subject is the stable provider identifier: the OIDC sub claim, or
	// "local:<username>" for a break-glass account.
	Subject string
	// Email is the address reported by the provider, empty when not granted.
	Email string
	// EmailVerified reports whether the provider vouches for the address. Only a
	// verified address can match the administrator email list, since a provider
	// may let a person type any address into their profile.
	EmailVerified bool
	// DisplayName is the name reported by the provider, empty when not granted.
	DisplayName string
	// Local marks an account that exists only for the break-glass login.
	Local bool
	// BootstrapAdmin promotes the account to the administrator tier. The
	// break-glass login sets it, because the purpose of that account is to
	// restore an instance that has lost its other administrators.
	BootstrapAdmin bool
}

// ProvisionMember finds the member account for an identity, creating it on first
// sight, and returns it together with the role it now holds.
//
// The administrator bootstrap only ever promotes: an account that already holds
// the admin tier keeps it even when it is no longer listed in the configuration,
// so removing an email from ADMIN_EMAILS does not lock an administrator out at
// the next sign-in. Demotion is an explicit action from the admin interface.
func (s *Service) ProvisionMember(ctx context.Context, identity Identity) (*ent.User, error) {
	if identity.Subject == "" {
		return nil, errors.New("a member identity must carry a subject")
	}

	user, err := s.client.User.Query().
		Where(entuser.SubjectEQ(identity.Subject)).
		Only(ctx)
	if err == nil {
		return s.refreshMember(ctx, user, identity), nil
	}
	if !ent.IsNotFound(err) {
		return nil, fmt.Errorf("looking up the member account: %w", err)
	}

	created, err := s.client.User.Create().
		SetSubject(identity.Subject).
		SetEmail(identity.Email).
		SetDisplayName(truncate(identity.DisplayName, maxDisplayName)).
		SetLocal(identity.Local).
		SetRole(entuser.Role(s.roleFor(identity))).
		Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("creating the member account: %w", err)
	}
	return created, nil
}

// refreshMember updates the mutable profile columns of an existing account and
// applies the administrator bootstrap when it promotes the account.
func (s *Service) refreshMember(ctx context.Context, user *ent.User, identity Identity) *ent.User {
	update := user.Update().
		SetEmail(identity.Email).
		SetDisplayName(truncate(identity.DisplayName, maxDisplayName))

	if s.shouldBeAdmin(identity) && user.Role != entuser.Role(domain.UserRoleAdmin) {
		update.SetRole(entuser.Role(domain.UserRoleAdmin))
	}

	refreshed, err := update.Save(ctx)
	if err != nil {
		// A failed refresh must not block sign-in: the stored profile is still
		// usable, so the error is reported through the log instead.
		slogError(ctx, "refreshing the member profile failed", "user_id", user.ID, "error", err)
		return user
	}
	return refreshed
}

// roleFor reports the role a brand new account should hold.
func (s *Service) roleFor(identity Identity) domain.UserRole {
	if s.shouldBeAdmin(identity) {
		return domain.UserRoleAdmin
	}
	return domain.UserRoleMember
}

// shouldBeAdmin reports whether an identity must hold the administrator tier,
// either because it is listed in the bootstrap configuration or because the
// credential that produced it is the break-glass one.
func (s *Service) shouldBeAdmin(identity Identity) bool {
	return identity.BootstrapAdmin || s.isAdminListed(identity)
}

// isAdminListed reports whether an identity appears in the administrator
// bootstrap lists.
func (s *Service) isAdminListed(identity Identity) bool {
	if identity.Email != "" && identity.EmailVerified && containsFold(s.admin.emails, identity.Email) {
		return true
	}
	return slicesContains(s.admin.subjects, identity.Subject)
}

// truncate shortens a string to at most limit runes, appending nothing, so a
// provider name longer than the column cannot break provisioning.
func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

// slicesContains reports whether needle appears in haystack.
func slicesContains(haystack []string, needle string) bool {
	for _, item := range haystack {
		if item == needle {
			return true
		}
	}
	return false
}

// containsFold reports whether needle appears in haystack, ignoring case, which
// is how email addresses are compared in practice.
func containsFold(haystack []string, needle string) bool {
	for _, item := range haystack {
		if strings.EqualFold(item, needle) {
			return true
		}
	}
	return false
}

// localSubject builds the provider subject of a break-glass account.
func localSubject(username string) string {
	return "local:" + strings.TrimSpace(username)
}
