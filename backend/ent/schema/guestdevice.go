package schema

import (
	"time"

	"entgo.io/ent"
	"entgo.io/ent/schema/edge"
	"entgo.io/ent/schema/field"
)

// GuestDevice represents one browser or device that has joined at least one
// party as a guest. A device can hold several guest identities, one per party,
// which is why the relation to GuestIdentity is many-to-many.
type GuestDevice struct {
	ent.Schema
}

// Fields returns the column set of the guest_devices table.
func (GuestDevice) Fields() []ent.Field {
	return []ent.Field{
		field.String("token_hash").
			MaxLen(128).
			Unique().
			Comment("SHA-256 of the device token carried by the guest cookie."),
		field.Time("created_at").
			Immutable().
			Default(time.Now),
		field.Time("last_seen_at").
			Default(time.Now).
			UpdateDefault(time.Now),
	}
}

// Edges exposes the identities bound to this device.
func (GuestDevice) Edges() []ent.Edge {
	return []ent.Edge{
		edge.From("identities", GuestIdentity.Type).
			Ref("devices").
			Comment("Guest identities this device is allowed to act with."),
	}
}
