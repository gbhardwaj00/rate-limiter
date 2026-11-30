package limiter

import (
	"time"
)

// RateLimiter decides whether a request from userID at time now may proceed.
// A non-nil error means the limiter could not decide (e.g. Redis is down);
// callers should treat that as blocked (fail closed) and answer 503.
type RateLimiter interface {
	Allow(userID string, now time.Time) (bool, error)
}

var _ RateLimiter = (*Limiter)(nil)
var _ RateLimiter = (*RedisRateLimiter)(nil)
