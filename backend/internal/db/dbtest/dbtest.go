// Package dbtest seeds rows for Postgres-backed tests.
package dbtest

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

// SeedUser inserts a user and removes it after the test.
func SeedUser(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()

	userID := uuid.NewString()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO users (id, email, password_hash, created_at)
		VALUES ($1, $2, 'x', now())
	`, userID, userID+"@example.test")
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})
	return userID
}

// SeedTenant inserts a user, a tenant and the user's membership with the given
// role. Cleanup removes the tenant's invoices, counters and customers first.
func SeedTenant(t *testing.T, pool *pgxpool.Pool, role string) (tenantID, userID string) {
	t.Helper()

	tenantID = uuid.NewString()
	userID = SeedUser(t, pool)
	ctx := context.Background()

	_, err := pool.Exec(ctx, `
		INSERT INTO tenants (id, name, created_at) VALUES ($1, $2, now())
	`, tenantID, tenantID+"@example.test")
	require.NoError(t, err)

	_, err = pool.Exec(ctx, `
		INSERT INTO memberships (user_id, tenant_id, role, created_at)
		VALUES ($1, $2, $3, now())
	`, userID, tenantID, role)
	require.NoError(t, err)

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM invoices WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM invoice_counters WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM customers WHERE tenant_id = $1`, tenantID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})
	return tenantID, userID
}

// AddMember adds a user to an existing tenant with the given role.
func AddMember(t *testing.T, pool *pgxpool.Pool, tenantID, role string) string {
	t.Helper()

	userID := SeedUser(t, pool)
	_, err := pool.Exec(context.Background(), `
		INSERT INTO memberships (user_id, tenant_id, role, created_at)
		VALUES ($1, $2, $3, now())
	`, userID, tenantID, role)
	require.NoError(t, err)
	return userID
}
