package customer

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Mirac61/VentoryGo/backend/internal/db"
	"github.com/Mirac61/VentoryGo/backend/internal/db/dbtest"
	"github.com/Mirac61/VentoryGo/backend/internal/invoice"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setup returns a repository holding one customer of a fresh tenant.
func setup(t *testing.T) (*PostgresRepository, Customer) {
	t.Helper()
	if testing.Short() {
		t.Skip("needs Postgres")
	}
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		url = os.Getenv("DATABASE_URL")
	}
	require.NotEmpty(t, url, "TEST_DATABASE_URL or DATABASE_URL must be set, or run with -short")
	pool, err := db.NewPool(context.Background(), url)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	tenant, user := dbtest.SeedTenant(t, pool, "owner")
	repo := NewPostgresRepository(pool)
	c, err := repo.Create(Customer{
		ID: uuid.NewString(), TenantID: tenant, CreatedBy: user,
		Contact:         invoice.Contact{Name: "100% Bau_GmbH", City: "Berlin"},
		PaymentTermDays: new(30),
		CreatedAt:       time.Now().Truncate(time.Microsecond),
	})
	require.NoError(t, err)
	return repo, c
}

func TestCreateAndRead(t *testing.T) {
	repo, want := setup(t)

	got, err := repo.GetByID(want.ID, want.TenantID)

	require.NoError(t, err)
	assert.Equal(t, want.Name, got.Name)
	assert.Equal(t, want.City, got.City)
	assert.Equal(t, want.PaymentTermDays, got.PaymentTermDays)
}

func TestOtherTenantSeesNothing(t *testing.T) {
	repo, c := setup(t)
	c.TenantID = uuid.NewString()

	_, err := repo.GetByID(c.ID, c.TenantID)
	assert.ErrorIs(t, err, ErrNotFound)
	_, err = repo.Update(c)
	assert.ErrorIs(t, err, ErrNotFound)
	assert.ErrorIs(t, repo.Delete(c.ID, c.TenantID), ErrNotFound)
	_, total, err := repo.List(c.TenantID, ListQuery{Page: 1, PageSize: 25})
	require.NoError(t, err)
	assert.Zero(t, total)
}

func TestMalformedIDIsNotFound(t *testing.T) {
	repo, c := setup(t)

	_, err := repo.GetByID("abc", c.TenantID)

	assert.ErrorIs(t, err, ErrNotFound)
}

func TestSearchTakesWildcardsLiterally(t *testing.T) {
	repo, c := setup(t)

	for search, want := range map[string]int{"0% bau_": 1, "1%G": 0} {
		_, total, err := repo.List(c.TenantID, ListQuery{Search: search, Page: 1, PageSize: 25})
		require.NoError(t, err)
		assert.Equal(t, want, total, search)
	}
}
