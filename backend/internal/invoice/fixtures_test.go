package invoice

import (
	"testing"

	"github.com/Mirac61/VentoryGo/backend/internal/auth"
	"github.com/Mirac61/VentoryGo/backend/internal/db/dbtest"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Feste Mandanten fuer die Tests gegen das In-Memory-Repo, das keinen Foreign
// Key kennt. Die Postgres-Tests brauchen echte Zeilen und nehmen seedTenant.
var (
	testUserID    = uuid.MustParse("33333333-3333-3333-3333-333333333333")
	testTenantID  = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	testTenant    = testTenantID.String()
	otherTenantID = uuid.MustParse("22222222-2222-2222-2222-222222222222")
	otherTenant   = otherTenantID.String()
)

// seedTenant legt User, Mandant und Owner-Mitgliedschaft an und gibt die
// Mandanten-ID zurueck. invoices.tenant_id haengt per Foreign Key an tenants.
func seedTenant(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()

	tenantID, _ := dbtest.SeedTenant(t, pool, string(auth.RoleOwner))
	return tenantID
}

// addMember haengt einen zweiten User an einen bestehenden Mandanten.
func addMember(t *testing.T, pool *pgxpool.Pool, tenantID string) string {
	t.Helper()

	return dbtest.AddMember(t, pool, tenantID, string(auth.RoleMember))
}
