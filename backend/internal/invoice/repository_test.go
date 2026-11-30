package invoice

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNextCounter_ResetsOnNewYear(t *testing.T) {
	repo := NewRepository()

	first, err := repo.nextCounter(testTenant, time.Date(2025, 12, 31, 23, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Equal(t, 1, first)

	second, err := repo.nextCounter(testTenant, time.Date(2025, 12, 31, 23, 30, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Equal(t, 2, second)

	third, err := repo.nextCounter(testTenant, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	assert.Equal(t, 1, third)
}

func TestNextCounter_RunsPerTenant(t *testing.T) {
	repo := NewRepository()
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	for want := 1; want <= 3; want++ {
		for _, tenant := range []string{testTenant, otherTenant} {
			counter, err := repo.nextCounter(tenant, now)
			require.NoError(t, err)
			assert.Equalf(t, want, counter, "tenant %s", tenant)
		}
	}
}
