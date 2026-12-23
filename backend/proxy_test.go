package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Mirac61/VentoryGo/backend/internal/auth"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ipLimitedRouter(t *testing.T) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)

	rule := auth.Rule{Attempts: 1, Window: time.Hour}
	handler := auth.NewHandler(nil, true, &auth.RateLimits{
		Store: auth.NewMemoryRateLimitStore(), IP: rule, EmailIP: rule, Email: rule,
	})
	return newRouter(nil, nil, handler, stubSessionStore{}, stubMembershipStore{}, time.Hour, true)
}

// Broken JSON: 400 means let through, 429 blocked.
func statusFor(r *gin.Engine, remote, forwardedFor string) int {
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", strings.NewReader("{"))
	req.RemoteAddr = remote + ":1234"
	req.Header.Set("X-Forwarded-For", forwardedFor)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec.Code
}

func TestForwardedForIsIgnoredByDefault(t *testing.T) {
	r := ipLimitedRouter(t)

	require.Equal(t, http.StatusBadRequest, statusFor(r, "10.0.0.1", "203.0.113.1"))
	assert.Equal(t, http.StatusTooManyRequests, statusFor(r, "10.0.0.1", "203.0.113.2"))
}

func TestForwardedForCountsOnlyFromTrustedProxy(t *testing.T) {
	r := ipLimitedRouter(t)
	require.NoError(t, setTrustedProxies(r, "10.0.0.1, 192.168.0.0/24"))

	for _, proxy := range []string{"10.0.0.1", "192.168.0.7"} {
		t.Run("trusted "+proxy, func(t *testing.T) {
			client := "203.0.113." + proxy[len(proxy)-1:]
			require.Equal(t, http.StatusBadRequest, statusFor(r, proxy, client))
			assert.Equal(t, http.StatusTooManyRequests, statusFor(r, proxy, client))
		})
	}

	require.Equal(t, http.StatusBadRequest, statusFor(r, "10.9.9.9", "203.0.113.50"))
	assert.Equal(t, http.StatusTooManyRequests, statusFor(r, "10.9.9.9", "203.0.113.51"))
}

// A proxy appends the real client on the right; entries left of it are client input.
func TestForgedForwardedForEntryIsIgnoredBehindTrustedProxy(t *testing.T) {
	r := ipLimitedRouter(t)
	require.NoError(t, setTrustedProxies(r, "10.0.0.1"))

	require.Equal(t, http.StatusBadRequest, statusFor(r, "10.0.0.1", "198.51.100.1, 203.0.113.9"))
	assert.Equal(t, http.StatusTooManyRequests, statusFor(r, "10.0.0.1", "198.51.100.2, 203.0.113.9"))
}

func TestInvalidTrustedProxyIsRejected(t *testing.T) {
	for _, value := range []string{"proxy.local", "10.0.0.1,", "10.0.0.0/99"} {
		t.Run(value, func(t *testing.T) {
			assert.Error(t, setTrustedProxies(gin.New(), value))
		})
	}
}

// Uses the real router, so removing LimitIP from either route fails here.
func TestAuthRoutesAreRateLimited(t *testing.T) {
	for _, path := range []string{"/api/auth/register", "/api/auth/login"} {
		t.Run(path, func(t *testing.T) {
			r := ipLimitedRouter(t)

			require.Equal(t, http.StatusBadRequest, do(r, http.MethodPost, path, "{").Code)
			assert.Equal(t, http.StatusTooManyRequests, do(r, http.MethodPost, path, "{").Code)
		})
	}
}

func TestSpellingsOfOneAddressShareALimit(t *testing.T) {
	for _, pair := range [][2]string{
		{"2001:db8::1", "2001:0DB8:0:0:0:0:0:1"},
		{"203.0.113.9", "::ffff:203.0.113.9"},
	} {
		r := ipLimitedRouter(t)
		require.NoError(t, setTrustedProxies(r, "10.0.0.1"))

		require.Equal(t, http.StatusBadRequest, statusFor(r, "10.0.0.1", pair[0]))
		assert.Equal(t, http.StatusTooManyRequests, statusFor(r, "10.0.0.1", pair[1]), pair[1])
	}
}
