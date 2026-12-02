package auth

import (
	"context"
	"fmt"
	"log"
	"math"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Mirac61/VentoryGo/backend/internal/httperror"
	"github.com/gin-gonic/gin"
)

var ErrRateLimited = &httperror.Error{
	Status:  http.StatusTooManyRequests,
	Code:    "RATE_LIMITED",
	Message: "too many requests, please try again later",
}

// A Rule without Pauses is a fixed window: Attempts per Window.
// With Pauses it allows Attempts first, then NextAttempts per stage. Each stage
// is followed by the next pause; the last one repeats.
type Rule struct {
	Attempts     int
	Window       time.Duration
	NextAttempts int
	Pauses       []time.Duration
	ResetAfter   time.Duration
}

type RateLimitStore interface {
	// Take must check and count atomically. 0 means allowed, otherwise it is the
	// time to wait. Rejected attempts are not counted.
	Take(ctx context.Context, key string, rule Rule) (time.Duration, error)
	Reset(ctx context.Context, key string) error
}

type rateEntry struct {
	used         int
	stage        int
	blockedUntil time.Time
	expiresAt    time.Time
}

// MemoryRateLimitStore is per instance and empty after a restart.
// Multiple instances need a shared store.
type MemoryRateLimitStore struct {
	mu      sync.Mutex
	entries map[string]*rateEntry
	now     func() time.Time
	lastGC  time.Time
}

func NewMemoryRateLimitStore() *MemoryRateLimitStore {
	return &MemoryRateLimitStore{entries: make(map[string]*rateEntry), now: time.Now}
}

func (s *MemoryRateLimitStore) Take(_ context.Context, key string, rule Rule) (time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	s.gc(now)

	e := s.entries[key]
	if e == nil || !now.Before(e.expiresAt) {
		e = &rateEntry{expiresAt: now.Add(rule.Window)}
		s.entries[key] = e
	}

	if len(rule.Pauses) == 0 {
		if e.used >= rule.Attempts {
			return e.expiresAt.Sub(now), nil
		}
		e.used++
		return 0, nil
	}

	if now.Before(e.blockedUntil) {
		return e.blockedUntil.Sub(now), nil
	}
	allowed := rule.Attempts
	if e.stage > 0 {
		allowed = rule.NextAttempts
	}
	e.used++
	e.expiresAt = now.Add(rule.ResetAfter)
	if e.used >= allowed {
		e.blockedUntil = now.Add(rule.Pauses[min(e.stage, len(rule.Pauses)-1)])
		e.stage++
		e.used = 0
	}
	return 0, nil
}

func (s *MemoryRateLimitStore) Reset(_ context.Context, key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.entries, key)
	return nil
}

func (s *MemoryRateLimitStore) gc(now time.Time) {
	if now.Sub(s.lastGC) < time.Minute {
		return
	}
	s.lastGC = now
	for key, e := range s.entries {
		if !now.Before(e.expiresAt) {
			delete(s.entries, key)
		}
	}
}

// A nil *RateLimits disables rate limiting.
type RateLimits struct {
	Store   RateLimitStore
	IP      Rule // login and registration combined
	EmailIP Rule
	Email   Rule
}

// allow writes the response itself when it rejects. It also rejects if the
// store fails.
func (l *RateLimits) allow(c *gin.Context, key string, rule Rule) bool {
	retry, err := l.Store.Take(c.Request.Context(), key, rule)
	if err != nil {
		httperror.WriteError(c, fmt.Errorf("rate limit: %w", err))
		return false
	}
	if retry > 0 {
		c.Header("Retry-After", strconv.Itoa(int(math.Ceil(retry.Seconds()))))
		httperror.WriteError(c, ErrRateLimited)
		return false
	}
	return true
}

// Keep this order: otherwise a blocked IP uses up the email limit and locks the
// account for everyone.
func (l *RateLimits) allowLogin(c *gin.Context, email string) (emailIPKey string, ok bool) {
	email = normalizeEmail(email)
	emailIPKey = "login:" + c.ClientIP() + "|" + email
	return emailIPKey, l.allow(c, emailIPKey, l.EmailIP) && l.allow(c, "email:"+email, l.Email)
}

func (l *RateLimits) reset(ctx context.Context, key string) {
	// Only log: a valid login must not fail because of this.
	if err := l.Store.Reset(ctx, key); err != nil {
		log.Printf("rate limit reset: %v", err)
	}
}

func RateLimitsFromEnv() (*RateLimits, error) {
	enabled := true
	if value := os.Getenv("RATE_LIMIT_ENABLED"); value != "" {
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return nil, fmt.Errorf("invalid RATE_LIMIT_ENABLED %q: %w", value, err)
		}
		enabled = parsed
	}
	if !enabled {
		return nil, nil
	}

	env := envReader{}
	limits := &RateLimits{
		Store: NewMemoryRateLimitStore(),
		IP: Rule{
			Attempts: env.count("RATE_LIMIT_IP_ATTEMPTS", 30),
			Window:   env.duration("RATE_LIMIT_IP_WINDOW", 15*time.Minute),
		},
		EmailIP: Rule{
			Attempts:     env.count("RATE_LIMIT_LOGIN_ATTEMPTS", 6),
			NextAttempts: env.count("RATE_LIMIT_LOGIN_NEXT_ATTEMPTS", 3),
			Pauses: env.durations("RATE_LIMIT_PAUSES",
				[]time.Duration{3 * time.Minute, 7 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour}),
			ResetAfter: env.duration("RATE_LIMIT_RESET_AFTER", 24*time.Hour),
		},
		Email: Rule{
			Attempts: env.count("RATE_LIMIT_EMAIL_ATTEMPTS", 100),
			Window:   env.duration("RATE_LIMIT_EMAIL_WINDOW", time.Hour),
		},
	}
	if env.err != nil {
		return nil, env.err
	}
	// Otherwise the stage expires while the pause is still running.
	if longest := slices.Max(limits.EmailIP.Pauses); limits.EmailIP.ResetAfter <= longest {
		return nil, fmt.Errorf("invalid RATE_LIMIT_RESET_AFTER %s: must be longer than the longest pause (%s)",
			limits.EmailIP.ResetAfter, longest)
	}
	return limits, nil
}

type envReader struct{ err error }

func (r *envReader) fail(name, value, reason string) {
	if r.err == nil {
		r.err = fmt.Errorf("invalid %s %q: %s", name, value, reason)
	}
}

func (r *envReader) count(name string, fallback int) int {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	n, err := strconv.Atoi(value)
	if err != nil || n <= 0 {
		r.fail(name, value, "must be a positive integer")
	}
	return n
}

func (r *envReader) duration(name string, fallback time.Duration) time.Duration {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	return r.parse(name, value)
}

func (r *envReader) durations(name string, fallback []time.Duration) []time.Duration {
	value := os.Getenv(name)
	if value == "" {
		return fallback
	}
	var out []time.Duration
	for part := range strings.SplitSeq(value, ",") {
		out = append(out, r.parse(name, strings.TrimSpace(part)))
	}
	return out
}

func (r *envReader) parse(name, value string) time.Duration {
	d, err := time.ParseDuration(value)
	if err != nil || d <= 0 {
		r.fail(name, value, "must be a positive duration such as 15m")
	}
	return d
}
