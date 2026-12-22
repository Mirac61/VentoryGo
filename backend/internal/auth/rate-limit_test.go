package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Mirac61/VentoryGo/backend/internal/httperror"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) advance(d time.Duration) { c.now = c.now.Add(d) }

func clockedStore() (*MemoryRateLimitStore, *fakeClock) {
	clock := &fakeClock{now: time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)}
	store := NewMemoryRateLimitStore()
	store.now = func() time.Time { return clock.now }
	return store, clock
}

func take(t *testing.T, store RateLimitStore, key string, rule Rule) time.Duration {
	t.Helper()
	retry, err := store.Take(context.Background(), key, rule)
	require.NoError(t, err)
	return retry
}

func allowN(t *testing.T, store RateLimitStore, key string, rule Rule, n int) {
	t.Helper()
	for i := range n {
		require.Zero(t, take(t, store, key, rule), "attempt %d of %d", i+1, n)
	}
}

var stagedRule = Rule{
	Attempts:     6,
	NextAttempts: 3,
	Pauses:       []time.Duration{3 * time.Minute, 7 * time.Minute},
	ResetAfter:   24 * time.Hour,
}

func TestStagedRulePausesGrowAndLastOneRepeats(t *testing.T) {
	store, clock := clockedStore()

	allowN(t, store, "k", stagedRule, 6)
	assert.Equal(t, 3*time.Minute, take(t, store, "k", stagedRule))

	// Requests during a pause do not extend it.
	clock.advance(time.Minute)
	assert.Equal(t, 2*time.Minute, take(t, store, "k", stagedRule))

	clock.advance(2 * time.Minute)
	allowN(t, store, "k", stagedRule, 3)
	assert.Equal(t, 7*time.Minute, take(t, store, "k", stagedRule))

	clock.advance(7 * time.Minute)
	allowN(t, store, "k", stagedRule, 3)
	assert.Equal(t, 7*time.Minute, take(t, store, "k", stagedRule))
}

func TestStagedRuleCountsSlowAttempts(t *testing.T) {
	store, clock := clockedStore()

	for range 6 {
		require.Zero(t, take(t, store, "k", stagedRule))
		clock.advance(time.Minute)
	}
	assert.Equal(t, 2*time.Minute, take(t, store, "k", stagedRule))
}

func TestStagedRuleForgetsOnlyAfterQuietPeriod(t *testing.T) {
	store, clock := clockedStore()
	allowN(t, store, "k", stagedRule, 6)

	clock.advance(24*time.Hour - time.Second)
	allowN(t, store, "k", stagedRule, 3)
	require.NotZero(t, take(t, store, "k", stagedRule), "stage 2 allows only 3 attempts")

	clock.advance(24 * time.Hour)
	allowN(t, store, "k", stagedRule, 6)
}

func TestStagedRuleQuietPeriodIgnoresRejectedAttempts(t *testing.T) {
	store, clock := clockedStore()
	allowN(t, store, "k", stagedRule, 6)

	clock.advance(time.Minute)
	require.NotZero(t, take(t, store, "k", stagedRule))

	clock.advance(24*time.Hour - time.Minute)
	allowN(t, store, "k", stagedRule, 6)
}

func TestWindowRuleAllowsAgainAfterWindow(t *testing.T) {
	store, clock := clockedStore()
	rule := Rule{Attempts: 2, Window: 15 * time.Minute}

	allowN(t, store, "k", rule, 1)
	clock.advance(5 * time.Minute)
	allowN(t, store, "k", rule, 1)
	assert.Equal(t, 10*time.Minute, take(t, store, "k", rule))

	clock.advance(5 * time.Minute)
	assert.Equal(t, 5*time.Minute, take(t, store, "k", rule))

	clock.advance(5 * time.Minute)
	allowN(t, store, "k", rule, 2)
}

func TestStoreResetAndIndependentKeys(t *testing.T) {
	store, _ := clockedStore()
	rule := Rule{Attempts: 1, Window: time.Minute}

	allowN(t, store, "a", rule, 1)
	allowN(t, store, "b", rule, 1)
	require.NoError(t, store.Reset(context.Background(), "a"))

	allowN(t, store, "a", rule, 1)
	assert.NotZero(t, take(t, store, "b", rule))
}

func TestStoreDeletesExpiredEntries(t *testing.T) {
	store, clock := clockedStore()
	allowN(t, store, "short", Rule{Attempts: 1, Window: time.Minute}, 1)
	allowN(t, store, "long", Rule{Attempts: 1, Window: time.Hour}, 1)

	clock.advance(2 * time.Minute)
	allowN(t, store, "new", Rule{Attempts: 1, Window: time.Minute}, 1)

	assert.NotContains(t, store.entries, "short")
	assert.Contains(t, store.entries, "long")
	assert.Len(t, store.entries, 2)
}

// loose never triggers in any test.
var loose = Rule{Attempts: 1000, Window: time.Hour}

const (
	limitEmail    = "max@example.com"
	limitPassword = "correct horse battery"
)

func limitedRouter(t *testing.T, limits *RateLimits) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	service, _ := serviceWithUser(t, limitEmail, limitPassword)
	h := NewHandler(service, true, limits)

	r := gin.New()
	require.NoError(t, r.SetTrustedProxies(nil))
	r.POST("/register", h.LimitIP, h.Register)
	r.POST("/login", h.LimitIP, h.Login)
	return r
}

func testLimits(ip, emailIP, email Rule) *RateLimits {
	return &RateLimits{Store: NewMemoryRateLimitStore(), IP: ip, EmailIP: emailIP, Email: email}
}

func post(r *gin.Engine, path, ip, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = ip + ":1234"
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func login(r *gin.Engine, ip, email, password string) *httptest.ResponseRecorder {
	return post(r, "/login", ip, fmt.Sprintf(`{"email":%q,"password":%q}`, email, password))
}

func window(attempts int) Rule { return Rule{Attempts: attempts, Window: time.Hour} }

func TestLoginDecisionTable(t *testing.T) {
	blocked := Rule{Attempts: 0, Window: 90 * time.Second}
	const unknown = "nobody@example.com"

	for _, tc := range []struct {
		name               string
		ip, emailIP, email Rule
		address, password  string
		want               int
	}{
		{"R1 IP blocked", blocked, loose, loose, limitEmail, limitPassword, http.StatusTooManyRequests},
		{"R2 email+IP blocked", loose, blocked, loose, limitEmail, limitPassword, http.StatusTooManyRequests},
		{"R3 email blocked", loose, loose, blocked, limitEmail, limitPassword, http.StatusTooManyRequests},
		{"R4 unknown email", loose, loose, loose, unknown, limitPassword, http.StatusUnauthorized},
		{"R5 wrong password", loose, loose, loose, limitEmail, "wrong", http.StatusUnauthorized},
		{"R6 correct password", loose, loose, loose, limitEmail, limitPassword, http.StatusNoContent},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := limitedRouter(t, testLimits(tc.ip, tc.emailIP, tc.email))

			rec := login(r, "192.0.2.1", tc.address, tc.password)

			require.Equal(t, tc.want, rec.Code)
			assert.Equal(t, tc.want == http.StatusNoContent, len(rec.Result().Cookies()) > 0, "session cookie")
			wantRetry := ""
			if tc.want == http.StatusTooManyRequests {
				wantRetry = "90"
			}
			assert.Equal(t, wantRetry, rec.Header().Get("Retry-After"))
		})
	}
}

// State transitions with the production defaults, through the real login handler.
func TestLoginStagesWithDefaultLimits(t *testing.T) {
	clearRateLimitEnv(t)
	limits, err := RateLimitsFromEnv()
	require.NoError(t, err)
	clock := &fakeClock{now: time.Date(2026, time.January, 1, 12, 0, 0, 0, time.UTC)}
	limits.Store.(*MemoryRateLimitStore).now = func() time.Time { return clock.now }
	r := limitedRouter(t, limits)

	try := func(password string) *httptest.ResponseRecorder {
		return login(r, "192.0.2.1", limitEmail, password)
	}
	useUpStage := func(attempts int, pause time.Duration) {
		t.Helper()
		for i := range attempts {
			require.Equal(t, http.StatusUnauthorized, try("wrong").Code, "attempt %d before pause %s", i+1, pause)
		}
		rec := try(limitPassword)
		require.Equal(t, http.StatusTooManyRequests, rec.Code)
		require.Equal(t, fmt.Sprint(pause.Seconds()), rec.Header().Get("Retry-After"))
	}
	waitOut := func(pause time.Duration) {
		t.Helper()
		clock.advance(pause - time.Second)
		require.Equal(t, "1", try(limitPassword).Header().Get("Retry-After"), "one second before the end")
		clock.advance(time.Second)
	}

	attempts := 6
	for _, pause := range []time.Duration{
		3 * time.Minute, 7 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, time.Hour,
	} {
		useUpStage(attempts, pause)
		waitOut(pause)
		attempts = 3
	}

	require.Equal(t, http.StatusNoContent, try(limitPassword).Code)
	useUpStage(6, 3*time.Minute)
}

func TestSuccessfulLoginResetsOnlyItsOwnCounter(t *testing.T) {
	for _, tc := range []struct {
		name               string
		ip, emailIP, email Rule
		failingIP, nextIP  string
	}{
		{"other IP keeps its email+IP counter", loose, window(1), loose, "192.0.2.2", "192.0.2.2"},
		{"email counter stays", loose, loose, window(2), "192.0.2.2", "192.0.2.3"},
		{"IP counter stays", window(2), loose, loose, "192.0.2.1", "192.0.2.1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := limitedRouter(t, testLimits(tc.ip, tc.emailIP, tc.email))

			require.Equal(t, http.StatusUnauthorized, login(r, tc.failingIP, limitEmail, "wrong").Code)
			require.Equal(t, http.StatusNoContent, login(r, "192.0.2.1", limitEmail, limitPassword).Code)

			assert.Equal(t, http.StatusTooManyRequests, login(r, tc.nextIP, limitEmail, limitPassword).Code)
		})
	}
}

type failingResetStore struct{ *MemoryRateLimitStore }

func (failingResetStore) Reset(context.Context, string) error { return fmt.Errorf("reset failed") }

func TestFailedResetDoesNotBreakLogin(t *testing.T) {
	limits := testLimits(loose, loose, loose)
	limits.Store = failingResetStore{NewMemoryRateLimitStore()}

	rec := login(limitedRouter(t, limits), "192.0.2.1", limitEmail, limitPassword)

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.NotEmpty(t, rec.Result().Cookies())
}

type fixedWaitStore struct{ wait time.Duration }

func (s fixedWaitStore) Take(context.Context, string, Rule) (time.Duration, error) {
	return s.wait, nil
}

func (fixedWaitStore) Reset(context.Context, string) error { return nil }

func TestRetryAfterRoundsUpToWholeSeconds(t *testing.T) {
	for wait, want := range map[time.Duration]string{
		time.Nanosecond:         "1",
		time.Second:             "1",
		1001 * time.Millisecond: "2",
	} {
		r := limitedRouter(t, &RateLimits{Store: fixedWaitStore{wait}})

		assert.Equal(t, want, login(r, "192.0.2.1", limitEmail, "wrong").Header().Get("Retry-After"), wait.String())
	}
}

func TestEmailSpellingAndIPv6Counters(t *testing.T) {
	r := limitedRouter(t, testLimits(loose, window(1), loose))

	require.Equal(t, http.StatusUnauthorized, login(r, "[2001:db8::1]", limitEmail, "wrong").Code)
	assert.Equal(t, http.StatusTooManyRequests, login(r, "[2001:db8::1]", "MAX@Example.com", "wrong").Code)
	assert.Equal(t, http.StatusUnauthorized, login(r, "[2001:db8::2]", limitEmail, "wrong").Code)
}

func TestLoginBlocksWith429BeforeCheckingPassword(t *testing.T) {
	r := limitedRouter(t, testLimits(loose, Rule{Attempts: 2, Window: 90 * time.Second}, loose))

	for range 2 {
		require.Equal(t, http.StatusUnauthorized, login(r, "192.0.2.1", limitEmail, "falsch").Code)
	}
	rec := login(r, "192.0.2.1", limitEmail, limitPassword)

	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "90", rec.Header().Get("Retry-After"))
	assert.Contains(t, rec.Body.String(), `"code":"RATE_LIMITED"`)
	assert.Empty(t, rec.Result().Cookies())
}

func TestSuccessfulLoginResetsEmailAndIPCounter(t *testing.T) {
	r := limitedRouter(t, testLimits(loose, window(2), loose))

	for range 3 {
		require.Equal(t, http.StatusUnauthorized, login(r, "192.0.2.1", limitEmail, "falsch").Code)
		require.Equal(t, http.StatusNoContent, login(r, "192.0.2.1", limitEmail, limitPassword).Code)
	}
}

func TestEmailAndIPLimitDoesNotLockOutOtherIPs(t *testing.T) {
	r := limitedRouter(t, testLimits(loose, window(1), window(5)))

	require.Equal(t, http.StatusUnauthorized, login(r, "192.0.2.1", limitEmail, "falsch").Code)
	// Rejected requests must not use up the email limit.
	for range 20 {
		require.Equal(t, http.StatusTooManyRequests, login(r, "192.0.2.1", limitEmail, "falsch").Code)
	}

	assert.Equal(t, http.StatusNoContent, login(r, "192.0.2.2", limitEmail, limitPassword).Code)
}

// A blocked IP must stop before the email+IP and email counters are touched.
func TestBlockedIPDoesNotUseUpEmailCounters(t *testing.T) {
	limits := testLimits(window(1), window(5), window(5))
	r := limitedRouter(t, limits)

	require.Equal(t, http.StatusUnauthorized, login(r, "192.0.2.1", limitEmail, "falsch").Code)
	for range 20 {
		require.Equal(t, http.StatusTooManyRequests, login(r, "192.0.2.1", limitEmail, "falsch").Code)
	}

	store := limits.Store.(*MemoryRateLimitStore)
	assert.Equal(t, 1, store.entries["login:192.0.2.1|"+limitEmail].used)
	assert.Equal(t, 1, store.entries["email:"+limitEmail].used)
}

func TestEmailLimitHoldsAcrossIPsAndSpellings(t *testing.T) {
	r := limitedRouter(t, testLimits(loose, loose, window(2)))

	require.Equal(t, http.StatusUnauthorized, login(r, "192.0.2.1", limitEmail, "falsch").Code)
	require.Equal(t, http.StatusUnauthorized, login(r, "192.0.2.2", "MAX@Example.com", "falsch").Code)
	assert.Equal(t, http.StatusTooManyRequests, login(r, "192.0.2.3", limitEmail, "falsch").Code)
}

func TestUnknownEmailIsLimitedLikeKnownOne(t *testing.T) {
	statuses := func(email string) []int {
		r := limitedRouter(t, testLimits(loose, window(2), loose))
		var codes []int
		for range 3 {
			codes = append(codes, login(r, "192.0.2.1", email, "falsch").Code)
		}
		return codes
	}

	want := []int{http.StatusUnauthorized, http.StatusUnauthorized, http.StatusTooManyRequests}
	assert.Equal(t, want, statuses(limitEmail))
	assert.Equal(t, want, statuses("nobody@example.com"))
}

func TestConcurrentLoginsReachPasswordCheckAtMostLimitTimes(t *testing.T) {
	const limit, requests = 5, 50
	r := limitedRouter(t, testLimits(loose, window(limit), loose))

	start := make(chan struct{})
	var checked, rejected atomic.Int64
	var wg sync.WaitGroup
	for range requests {
		wg.Go(func() {
			<-start
			switch login(r, "192.0.2.1", limitEmail, "falsch").Code {
			case http.StatusUnauthorized:
				checked.Add(1)
			case http.StatusTooManyRequests:
				rejected.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()

	assert.EqualValues(t, limit, checked.Load())
	assert.EqualValues(t, requests-limit, rejected.Load())
}

func TestIPLimitCoversRegisterAndLogin(t *testing.T) {
	r := limitedRouter(t, testLimits(window(2), loose, loose))

	require.Equal(t, http.StatusBadRequest, post(r, "/register", "192.0.2.1", "{").Code)
	require.Equal(t, http.StatusBadRequest, post(r, "/login", "192.0.2.1", "{").Code)

	assert.Equal(t, http.StatusTooManyRequests, post(r, "/register", "192.0.2.1", "{").Code)
	assert.Equal(t, http.StatusTooManyRequests, login(r, "192.0.2.1", limitEmail, limitPassword).Code)
	assert.Equal(t, http.StatusNoContent, login(r, "192.0.2.2", limitEmail, limitPassword).Code)
}

func TestNilRateLimitsDisableLimiting(t *testing.T) {
	r := limitedRouter(t, nil)

	for range 40 {
		require.Equal(t, http.StatusBadRequest, post(r, "/login", "192.0.2.1", "{").Code)
	}
	assert.Equal(t, http.StatusNoContent, login(r, "192.0.2.1", limitEmail, limitPassword).Code)
}

type failingRateLimitStore struct{}

func (failingRateLimitStore) Take(context.Context, string, Rule) (time.Duration, error) {
	return 0, fmt.Errorf("store down")
}

func (failingRateLimitStore) Reset(context.Context, string) error { return nil }

// Status and cookies stay unchanged if the handler runs after a rejection. Only a
// second JSON object in the body shows it, so the password has to be wrong.
func TestRejectedRequestNeverReachesTheHandler(t *testing.T) {
	storeDown := &RateLimits{Store: failingRateLimitStore{}, IP: loose, EmailIP: loose, Email: loose}

	for _, tc := range []struct {
		name   string
		limits *RateLimits
		status int
		code   string
	}{
		{"IP blocked", testLimits(window(0), loose, loose), http.StatusTooManyRequests, "RATE_LIMITED"},
		{"store down", storeDown, http.StatusInternalServerError, "INTERNAL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := login(limitedRouter(t, tc.limits), "192.0.2.1", limitEmail, "wrong")

			require.Equal(t, tc.status, rec.Code)
			var body httperror.ErrorResponse
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), rec.Body.String())
			assert.Equal(t, tc.code, body.Code)
		})
	}
}

func emailOfLength(t *testing.T, length int) string {
	t.Helper()
	label := strings.Repeat("b", 63) + "."
	address := strings.Repeat("a", 60) + "@" + label + label + strings.Repeat("c", length-193) + ".com"
	require.Len(t, address, length)
	return address
}

func TestLoginEmailLengthBoundary(t *testing.T) {
	r := limitedRouter(t, nil)

	for length, want := range map[int]int{254: http.StatusUnauthorized, 255: http.StatusUnprocessableEntity} {
		assert.Equal(t, want, login(r, "192.0.2.1", emailOfLength(t, length), "wrong").Code, "length %d", length)
	}
}

// Register must not create accounts that login rejects.
func TestRegisterEmailLengthBoundary(t *testing.T) {
	r := limitedRouter(t, nil)

	for length, want := range map[int]int{254: http.StatusCreated, 255: http.StatusUnprocessableEntity} {
		body := fmt.Sprintf(`{"email":%q,"password":%q}`, emailOfLength(t, length), limitPassword)

		assert.Equal(t, want, post(r, "/register", "192.0.2.1", body).Code, "length %d", length)
	}
}

var rateLimitVariables = []string{
	"RATE_LIMIT_ENABLED", "RATE_LIMIT_IP_ATTEMPTS", "RATE_LIMIT_IP_WINDOW",
	"RATE_LIMIT_LOGIN_ATTEMPTS", "RATE_LIMIT_LOGIN_NEXT_ATTEMPTS", "RATE_LIMIT_PAUSES",
	"RATE_LIMIT_RESET_AFTER", "RATE_LIMIT_EMAIL_ATTEMPTS", "RATE_LIMIT_EMAIL_WINDOW",
}

func clearRateLimitEnv(t *testing.T) {
	t.Helper()
	for _, name := range rateLimitVariables {
		t.Setenv(name, "")
	}
}

func TestRateLimitsFromEnvDefaults(t *testing.T) {
	clearRateLimitEnv(t)

	limits, err := RateLimitsFromEnv()
	require.NoError(t, err)
	require.NotNil(t, limits)

	assert.Equal(t, Rule{Attempts: 30, Window: 15 * time.Minute}, limits.IP)
	assert.Equal(t, Rule{
		Attempts:     6,
		NextAttempts: 3,
		Pauses:       []time.Duration{3 * time.Minute, 7 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour},
		ResetAfter:   24 * time.Hour,
	}, limits.EmailIP)
	assert.Equal(t, Rule{Attempts: 100, Window: time.Hour}, limits.Email)
}

func TestRateLimitsFromEnvOverrides(t *testing.T) {
	clearRateLimitEnv(t)
	t.Setenv("RATE_LIMIT_LOGIN_ATTEMPTS", "2")
	t.Setenv("RATE_LIMIT_PAUSES", "1s, 2s")

	limits, err := RateLimitsFromEnv()
	require.NoError(t, err)

	assert.Equal(t, 2, limits.EmailIP.Attempts)
	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second}, limits.EmailIP.Pauses)
}

func TestRateLimitsFromEnvCanBeEnabledExplicitly(t *testing.T) {
	clearRateLimitEnv(t)
	t.Setenv("RATE_LIMIT_ENABLED", "true")

	limits, err := RateLimitsFromEnv()
	require.NoError(t, err)
	assert.NotNil(t, limits)
}

func TestRateLimitsFromEnvCanBeDisabled(t *testing.T) {
	clearRateLimitEnv(t)
	t.Setenv("RATE_LIMIT_ENABLED", "false")

	limits, err := RateLimitsFromEnv()
	require.NoError(t, err)
	assert.Nil(t, limits)
}

func TestResetAfterMustExceedLongestPause(t *testing.T) {
	for value, valid := range map[string]bool{"60m": false, "61m": true} {
		clearRateLimitEnv(t)
		t.Setenv("RATE_LIMIT_RESET_AFTER", value)

		_, err := RateLimitsFromEnv()
		assert.Equal(t, valid, err == nil, value)
	}
}

func TestRateLimitsFromEnvRejectsInvalidValues(t *testing.T) {
	for name, value := range map[string]string{
		"RATE_LIMIT_ENABLED":             "off",
		"RATE_LIMIT_IP_ATTEMPTS":         "0",
		"RATE_LIMIT_IP_WINDOW":           "15",
		"RATE_LIMIT_LOGIN_ATTEMPTS":      "-1",
		"RATE_LIMIT_LOGIN_NEXT_ATTEMPTS": "three",
		"RATE_LIMIT_PAUSES":              "3m,,7m",
		"RATE_LIMIT_RESET_AFTER":         "30m", // shorter than the longest pause
		"RATE_LIMIT_EMAIL_ATTEMPTS":      "x",
		"RATE_LIMIT_EMAIL_WINDOW":        "-1h",
	} {
		t.Run(name, func(t *testing.T) {
			clearRateLimitEnv(t)
			t.Setenv(name, value)

			_, err := RateLimitsFromEnv()
			assert.ErrorContains(t, err, name)
		})
	}
}

func TestLoginLimitIgnoresAddressSpelling(t *testing.T) {
	r := limitedRouter(t, testLimits(loose, window(1), loose))
	require.NoError(t, r.SetTrustedProxies([]string{"10.0.0.1"}))
	from := func(client string) int {
		req := httptest.NewRequest(http.MethodPost, "/login",
			strings.NewReader(fmt.Sprintf(`{"email":%q,"password":"wrong"}`, limitEmail)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Forwarded-For", client)
		req.RemoteAddr = "10.0.0.1:1234"
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec.Code
	}

	require.Equal(t, http.StatusUnauthorized, from("2001:db8::1"))
	assert.Equal(t, http.StatusTooManyRequests, from("2001:0DB8:0:0:0:0:0:1"))
}
