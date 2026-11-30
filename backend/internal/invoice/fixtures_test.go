package invoice

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// Feste Mandanten fuer die Tests gegen das In-Memory-Repo, das keinen Foreign
// Key kennt. Die Postgres-Tests brauchen echte Zeilen und nehmen seedTenant.
var (
	testTenantID  = uuid.MustParse("11111111-1111-1111-1111-111111111111")
	testTenant    = testTenantID.String()
	otherTenantID = uuid.MustParse("22222222-2222-2222-2222-222222222222")
	otherTenant   = otherTenantID.String()
)

// seedTenant legt User, Mandant und Owner-Mitgliedschaft an und gibt die
// Mandanten-ID zurueck. invoices.tenant_id haengt per Foreign Key an tenants.
// Das Aufraeumen nimmt Rechnungen und Zaehler des Mandanten mit.
func seedTenant(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()

	tenantID := uuid.NewString()
	userID := uuid.NewString()
	ctx := context.Background()

	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, email, password_hash, created_at)
		VALUES ($1, $2, 'x', now())
	`, userID, userID+"@example.test")
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO tenants (id, name, created_at) VALUES ($1, $2, now())
	`, tenantID, tenantID+"@example.test")
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO memberships (user_id, tenant_id, role, created_at)
		VALUES ($1, $2, 'owner', now())
	`, userID, tenantID)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM invoices WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM invoice_counters WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	return tenantID
}

// addMember haengt einen zweiten User an einen bestehenden Mandanten.
func addMember(t *testing.T, pool *pgxpool.Pool, tenantID string) string {
	t.Helper()

	userID := uuid.NewString()
	ctx := context.Background()

	_, err := pool.Exec(ctx, `
		INSERT INTO users (id, email, password_hash, created_at)
		VALUES ($1, $2, 'x', now())
	`, userID, userID+"@example.test")
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO memberships (user_id, tenant_id, role, created_at)
		VALUES ($1, $2, 'member', now())
	`, userID, tenantID)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})
	return userID
}
