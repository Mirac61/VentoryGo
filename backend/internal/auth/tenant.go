package auth

import (
	"context"
	"github.com/google/uuid"
	"time"
)

type Role string

const (
	RoleOwner  Role = "owner"
	RoleMember Role = "member"
)

// Tenant is what registration creates next to the user and membership.
// NumberPrefix and Timezone are not needed in Go yet: numbering reads them
// straight from the tenants row.
type Tenant struct {
	ID        string
	Name      string
	CreatedAt time.Time
}

// MembershipStore resolves the tenant a request belongs to. Later this is the
// active tenant from the session; today it is the single membership.
type MembershipStore interface {
	ActiveTenant(ctx context.Context, userID uuid.UUID) (tenantID string, role Role, err error)
}
