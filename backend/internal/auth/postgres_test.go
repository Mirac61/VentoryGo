package auth

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Mirac61/VentoryGo/backend/internal/db"
	"github.com/Mirac61/VentoryGo/backend/internal/db/dbtest"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testDSN(t *testing.T) string {
	t.Helper()

	if testing.Short() {
		t.Skip("skipping postgres test in short mode")
	}

	for _, key := range []string{"TEST_DATABASE_URL", "DATABASE_URL"} {
		if dsn := os.Getenv(key); dsn != "" {
			return dsn
		}
	}
	t.Fatal("TEST_DATABASE_URL or DATABASE_URL must be set, or run with -short")
	return ""
}

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()

	pool, err := db.NewPool(context.Background(), testDSN(t))
	require.NoError(t, err)
	t.Cleanup(pool.Close)
	return pool
}

func testEmail(local string) string {
	return local + "+" + uuid.NewString() + "@example.test"
}

func newTestUser(t *testing.T, email string) User {
	t.Helper()

	hash, err := hashPassword("correct horse battery")
	require.NoError(t, err)

	return User{
		ID:           uuid.NewString(),
		Email:        email,
		PasswordHash: hash,
		CreatedAt:    time.Now().UTC(),
	}
}

func createTestUser(t *testing.T, repo *PostgresRepository, pool *pgxpool.Pool, user User) error {
	t.Helper()

	tenant := Tenant{ID: uuid.NewString(), Name: user.Email, CreatedAt: user.CreatedAt}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM users WHERE id = $1`, user.ID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenant.ID)
	})
	return repo.Create(context.Background(), user, tenant)
}

func TestPostgresCreateRollsBackTenantOnDuplicateEmail(t *testing.T) {
	pool := testPool(t)
	repo := NewPostgresRepository(pool)
	ctx := context.Background()

	email := testEmail("rollback")
	first := newTestUser(t, email)
	require.NoError(t, createTestUser(t, repo, pool, first))

	second := newTestUser(t, email)
	secondTenant := Tenant{ID: uuid.NewString(), Name: email, CreatedAt: second.CreatedAt}

	assert.ErrorIs(t, repo.Create(ctx, second, secondTenant), ErrEmailTaken)

	var tenantExists, membershipExists bool
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM tenants WHERE id = $1)`, secondTenant.ID).Scan(&tenantExists))
	assert.False(t, tenantExists, "ein fehlgeschlagener Insert darf keinen Mandanten hinterlassen")

	require.NoError(t, pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM memberships WHERE user_id = $1)`, second.ID).Scan(&membershipExists))
	assert.False(t, membershipExists, "ein fehlgeschlagener Insert darf keine Mitgliedschaft hinterlassen")
}

func TestPostgresCreateRollsBackUserOnDuplicateTenant(t *testing.T) {
	pool := testPool(t)
	repo := NewPostgresRepository(pool)
	ctx := context.Background()

	tenantID, _ := dbtest.SeedTenant(t, pool, string(RoleOwner))
	user := newTestUser(t, testEmail("rollback-tenant"))
	tenant := Tenant{ID: tenantID, Name: user.Email, CreatedAt: user.CreatedAt}

	require.Error(t, repo.Create(ctx, user, tenant))

	var exists bool
	require.NoError(t, pool.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM users WHERE id = $1)`, user.ID).Scan(&exists))
	assert.False(t, exists, "ein fehlgeschlagener Tenant-Insert darf keinen User hinterlassen")
}

func TestPostgresActiveTenantReturnsTheMembership(t *testing.T) {
	pool := testPool(t)
	store := NewPostgresMembershipStore(pool)
	userID := createSessionUser(t, pool)

	tenantID, role, err := store.ActiveTenant(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, RoleOwner, role)

	var want string
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT tenant_id FROM memberships WHERE user_id = $1`, userID).Scan(&want))
	assert.Equal(t, want, tenantID)
}

func TestPostgresActiveTenantRejectsUserWithoutMembership(t *testing.T) {
	pool := testPool(t)
	store := NewPostgresMembershipStore(pool)
	userID := createSessionUser(t, pool)

	_, err := pool.Exec(context.Background(), `DELETE FROM memberships WHERE user_id = $1`, userID)
	require.NoError(t, err)

	_, _, err = store.ActiveTenant(context.Background(), userID)
	assert.ErrorIs(t, err, ErrNoTenant)
}

func TestPostgresCreateStoresUser(t *testing.T) {
	pool := testPool(t)
	repo := NewPostgresRepository(pool)

	user := newTestUser(t, testEmail("stores"))
	require.NoError(t, createTestUser(t, repo, pool, user))

	var email, storedHash string
	err := pool.QueryRow(context.Background(),
		`SELECT email, password_hash FROM users WHERE id = $1`, user.ID).Scan(&email, &storedHash)
	require.NoError(t, err)

	assert.Equal(t, user.Email, email)
	assert.True(t, strings.HasPrefix(storedHash, "$argon2id$"),
		"gespeicherter Hash %q ist kein Argon2id-PHC-String", storedHash)
}

func TestPostgresCreateRejectsDuplicateEmailIgnoringCase(t *testing.T) {
	pool := testPool(t)
	repo := NewPostgresRepository(pool)

	email := testEmail("duplicate")

	first := newTestUser(t, strings.ToUpper(email))
	require.NoError(t, createTestUser(t, repo, pool, first))

	second := newTestUser(t, email)
	require.NotEqual(t, first.ID, second.ID)

	assert.ErrorIs(t, createTestUser(t, repo, pool, second), ErrEmailTaken)
}

func TestPostgresFindByEmailIgnoresCase(t *testing.T) {
	pool := testPool(t)
	repo := NewPostgresRepository(pool)

	email := testEmail("findme")
	user := newTestUser(t, strings.ToUpper(email))
	require.NoError(t, createTestUser(t, repo, pool, user))

	found, err := repo.FindByEmail(context.Background(), email)
	require.NoError(t, err)

	assert.Equal(t, user.ID, found.ID)
	assert.Equal(t, user.PasswordHash, found.PasswordHash)
	assert.WithinDuration(t, user.CreatedAt, found.CreatedAt, time.Second)
}

func TestPostgresFindByEmailReportsUnknownEmail(t *testing.T) {
	repo := NewPostgresRepository(testPool(t))

	_, err := repo.FindByEmail(context.Background(), testEmail("nobody"))
	assert.ErrorIs(t, err, ErrUserNotFound)
}

// Sessions haengen per ON DELETE CASCADE am User, das Cleanup aus dbtest
// raeumt sie also mit ab.
func createSessionUser(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()

	_, userID := dbtest.SeedTenant(t, pool, string(RoleOwner))
	id, err := uuid.Parse(userID)
	require.NoError(t, err)
	return id
}

func createTestSession(t *testing.T, store *PostgresSessionStore, userID uuid.UUID, expiresAt time.Time) []byte {
	t.Helper()

	_, hash, err := newSessionToken()
	require.NoError(t, err)

	require.NoError(t, store.Create(context.Background(), Session{
		TokenHash: hash,
		UserID:    userID,
		CreatedAt: time.Now().UTC(),
		ExpiresAt: expiresAt,
	}))
	return hash
}

func countSessions(t *testing.T, pool *pgxpool.Pool, userID uuid.UUID) int {
	t.Helper()

	var count int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT count(*) FROM sessions WHERE user_id = $1`, userID).Scan(&count))
	return count
}

func TestSessionStoreCreateAndGetRoundtrip(t *testing.T) {
	pool := testPool(t)
	store := NewPostgresSessionStore(pool)

	userID := createSessionUser(t, pool)
	expiresAt := time.Now().UTC().Add(30 * 24 * time.Hour)
	hash := createTestSession(t, store, userID, expiresAt)

	got, err := store.Get(context.Background(), hash)
	require.NoError(t, err)

	assert.Equal(t, userID, got.UserID)
	assert.Equal(t, hash, got.TokenHash)
	assert.WithinDuration(t, expiresAt, got.ExpiresAt, time.Second)
}

func TestSessionStoreGetRejectsUnknownToken(t *testing.T) {
	pool := testPool(t)
	store := NewPostgresSessionStore(pool)

	_, hash, err := newSessionToken()
	require.NoError(t, err)

	_, err = store.Get(context.Background(), hash)
	assert.ErrorIs(t, err, ErrSessionNotFound)
}

func TestSessionStoreGetRejectsExpiredSession(t *testing.T) {
	pool := testPool(t)
	store := NewPostgresSessionStore(pool)

	userID := createSessionUser(t, pool)
	hash := createTestSession(t, store, userID, time.Now().UTC().Add(-time.Minute))

	_, err := store.Get(context.Background(), hash)
	assert.ErrorIs(t, err, ErrSessionNotFound)

	assert.Zero(t, countSessions(t, pool, userID),
		"abgelaufene Session muss beim Zugriff geloescht werden")
}

func TestSessionStoreTouchExtendsExpiry(t *testing.T) {
	pool := testPool(t)
	store := NewPostgresSessionStore(pool)

	userID := createSessionUser(t, pool)
	hash := createTestSession(t, store, userID, time.Now().UTC().Add(time.Hour))

	extended := time.Now().UTC().Add(30 * 24 * time.Hour)
	require.NoError(t, store.Touch(context.Background(), hash, extended))

	got, err := store.Get(context.Background(), hash)
	require.NoError(t, err)
	assert.WithinDuration(t, extended, got.ExpiresAt, time.Second)
}

func TestSessionStoreDeleteEndsOnlyOneSession(t *testing.T) {
	pool := testPool(t)
	store := NewPostgresSessionStore(pool)

	userID := createSessionUser(t, pool)
	expiresAt := time.Now().UTC().Add(time.Hour)
	laptop := createTestSession(t, store, userID, expiresAt)
	phone := createTestSession(t, store, userID, expiresAt)

	require.NoError(t, store.Delete(context.Background(), laptop))

	_, err := store.Get(context.Background(), laptop)
	assert.ErrorIs(t, err, ErrSessionNotFound)

	_, err = store.Get(context.Background(), phone)
	assert.NoError(t, err, "die zweite Session desselben Users muss bestehen bleiben")
}

func TestSessionStoreDeleteExpiredByUserSparesValidAndForeignSessions(t *testing.T) {
	pool := testPool(t)
	store := NewPostgresSessionStore(pool)

	valid := time.Now().UTC().Add(time.Hour)
	expired := time.Now().UTC().Add(-time.Hour)

	mine := createSessionUser(t, pool)
	createTestSession(t, store, mine, expired)
	myValidHash := createTestSession(t, store, mine, valid)

	other := createSessionUser(t, pool)
	createTestSession(t, store, other, expired)

	require.NoError(t, store.DeleteExpiredByUser(context.Background(), mine))

	assert.Equal(t, 1, countSessions(t, pool, mine), "nur die abgelaufene eigene Session faellt weg")

	_, err := store.Get(context.Background(), myValidHash)
	assert.NoError(t, err, "die gueltige eigene Session muss bestehen bleiben")

	assert.Equal(t, 1, countSessions(t, pool, other), "fremde Sessions duerfen nicht mitgeloescht werden")
}
