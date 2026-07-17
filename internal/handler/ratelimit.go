package handler

import (
	"math"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"
)

// rateLimiter is an in-memory, per-client token-bucket limiter used as flood
// protection. Each client (keyed by IP) owns a bucket that holds up to
// `capacity` tokens and refills at `refill` tokens per second; every request
// spends one token. When a bucket is empty the request is rejected with 429.
//
// It is safe for concurrent use. Idle buckets are evicted opportunistically so
// memory stays bounded even under a stream of distinct client IPs.
type rateLimiter struct {
	mu          sync.Mutex
	buckets     map[string]*tokenBucket
	capacity    float64
	refill      float64 // tokens per second
	ttl         time.Duration
	lastCleanup time.Time
}

type tokenBucket struct {
	tokens   float64
	lastSeen time.Time
}

// newRateLimiter builds a limiter allowing `limit` requests per `window`.
func newRateLimiter(limit int, window time.Duration) *rateLimiter {
	if limit < 1 {
		limit = 1
	}
	if window <= 0 {
		window = time.Minute
	}
	return &rateLimiter{
		buckets:     make(map[string]*tokenBucket),
		capacity:    float64(limit),
		refill:      float64(limit) / window.Seconds(),
		ttl:         3 * window,
		lastCleanup: time.Now(),
	}
}

// allow reports whether a request from key may proceed. When it may not, the
// returned duration is a hint for how long the caller should wait (Retry-After).
func (rl *rateLimiter) allow(key string) (bool, time.Duration) {
	now := time.Now()

	rl.mu.Lock()
	defer rl.mu.Unlock()

	rl.cleanup(now)

	b, ok := rl.buckets[key]
	if !ok {
		b = &tokenBucket{tokens: rl.capacity, lastSeen: now}
		rl.buckets[key] = b
	} else {
		elapsed := now.Sub(b.lastSeen).Seconds()
		b.tokens += elapsed * rl.refill
		if b.tokens > rl.capacity {
			b.tokens = rl.capacity
		}
		b.lastSeen = now
	}

	if b.tokens >= 1 {
		b.tokens--
		return true, 0
	}

	// Time until the bucket regains one whole token.
	deficit := 1 - b.tokens
	seconds := deficit / rl.refill
	retry := time.Duration(seconds * float64(time.Second))
	return false, retry
}

// cleanup evicts buckets untouched for longer than ttl. The caller must hold mu.
func (rl *rateLimiter) cleanup(now time.Time) {
	if now.Sub(rl.lastCleanup) < rl.ttl {
		return
	}
	for k, b := range rl.buckets {
		if now.Sub(b.lastSeen) > rl.ttl {
			delete(rl.buckets, k)
		}
	}
	rl.lastCleanup = now
}

// rateLimit returns middleware enforcing `limit` requests per `window` per
// client IP. Rejected requests get a 429 in the standard JSON error envelope
// along with a Retry-After header.
func rateLimit(limit int, window time.Duration) func(http.Handler) http.Handler {
	rl := newRateLimiter(limit, window)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			allowed, retry := rl.allow(clientIP(r))
			if !allowed {
				secs := int(math.Ceil(retry.Seconds()))
				if secs < 1 {
					secs = 1
				}
				w.Header().Set("Retry-After", strconv.Itoa(secs))
				writeError(w, http.StatusTooManyRequests, "rate limit exceeded", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// clientIP derives a stable per-client key. The RealIP middleware normalizes
// RemoteAddr from X-Forwarded-For / X-Real-IP upstream, so we can trust it here.
func clientIP(r *http.Request) string {
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}
