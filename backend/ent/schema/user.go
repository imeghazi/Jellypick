// Package schema defines the Jellypick entity model for ent code generation.
package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"

	"github.com/imeghazi/jellypick/backend/internal/domain"
)

// User holds a member account, automatically provisioned from the OIDC
// provider or created through the break-glass local login.
type User struct {
	ent.Schema
}

// Fields returns the column set of the users table.
func (User) Fields() []ent.Field {
	return []ent.Field{
		field.String("subject").
			MaxLen(255).
			Unique().
			Comment("Stable provider identity: the OIDC sub claim, or local:<username> for break-glass accounts."),
		field.String("email").
			Optional().
			MaxLen(320).
			Comment("Email reported by the provider, when the scope grants it."),
		field.String("display_name").
			MaxLen(120).
			Comment("Name shown to the other participants."),
		field.Enum("role").
			Values(string(domain.UserRoleAdmin), string(domain.UserRoleMember)).
			Default(string(domain.UserRoleMember)).
			Comment("Authorization tier. There is no moderator tier."),
		field.Bool("local").
			Default(false).
			Comment("True when the account exists only for the break-glass local login."),
		field.Time("created_at").
			Immutable().
			Default(time.Now),
		field.Time("updated_at").
			Default(time.Now).
			UpdateDefault(time.Now),
	}
}

// Edges declares the relations owned by a member. Every edge here is the "one"
// side of a relation whose foreign key lives on the other type.
func (User) Edges() []ent.Edge {
	return []ent.Edge{
		edge.To("local_credential", LocalCredential.Type).
			Comment("Optional local password, only used when the break-glass login is enabled."),
		edge.To("sessions", Session.Type).
			Comment("Active server-side sessions, one per device."),
		edge.To("participations", PartyParticipant.Type).
			Comment("Party memberships, as OWNER or MEMBER."),
		edge.To("owned_parties", Party.Type).
			Comment("Parties created by this member."),
	}
}
