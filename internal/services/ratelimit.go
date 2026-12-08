package services

import (
	"math"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

type visitorBucket struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// RateLimiter is a small in-memory, per-key token bucket suitable for a
// single-instance deployment. A shared store can replace it when scaling out.
type RateLimiter struct {
	mu        sync.Mutex
	buckets   map[string]*visitorBucket
	limit     rate.Limit
	burst     int
	retention time.Duration
	lastSweep time.Time
}

func NewRateLimiter(requests int, window time.Duration) *RateLimiter {
	if requests < 1 {
		requests = 1
	}
	if window < time.Minute {
		window = time.Minute
	}
	burst := requests
	if burst > 4 {
		burst = 4
	}
	if burst < 1 {
		burst = 1
	}
	return &RateLimiter{
		buckets:   make(map[string]*visitorBucket),
		limit:     rate.Limit(float64(requests) / window.Seconds()),
		burst:     burst,
		retention: window * 2,
		lastSweep: time.Now(),
	}
}

// Allow reports whether a request from key may proceed.
func (l *RateLimiter) Allow(key string) bool {
	now := time.Now()

	l.mu.Lock()
	defer l.mu.Unlock()

	l.sweepLocked(now)

	bucket, ok := l.buckets[key]
	if !ok {
		bucket = &visitorBucket{limiter: rate.NewLimiter(l.limit, l.burst)}
		l.buckets[key] = bucket
	}
	bucket.lastSeen = now
	return bucket.limiter.AllowN(now, 1)
}

// RetryAfter is a conservative retry hint for a throttled caller.
func (l *RateLimiter) RetryAfter() time.Duration {
	if l.limit <= 0 {
		return time.Minute
	}
	seconds := math.Ceil(1 / float64(l.limit))
	if seconds < 30 {
		seconds = 30
	}
	return time.Duration(seconds) * time.Second
}

func (l *RateLimiter) sweepLocked(now time.Time) {
	if now.Sub(l.lastSweep) < 10*time.Minute && len(l.buckets) < 5000 {
		return
	}
	for key, bucket := range l.buckets {
		if now.Sub(bucket.lastSeen) > l.retention {
			delete(l.buckets, key)
		}
	}
	l.lastSweep = now
}
