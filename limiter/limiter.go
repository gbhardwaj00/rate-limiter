package limiter

import (
	"sync"
	"time"
)

type tokenBucket struct {
	tokens         int
	lastRefillTime time.Time
}

type Limiter struct {
	bucketCapacity  int
	refillPerMinute int
	userBuckets     map[string]*tokenBucket
	mu              sync.Mutex
}

func NewLimiter(bucketCapacity int, refillPerMinute int) *Limiter {
	return &Limiter{
		bucketCapacity:  bucketCapacity,
		refillPerMinute: refillPerMinute,
		userBuckets:     make(map[string]*tokenBucket),
		mu:              sync.Mutex{},
	}
}

func (l *Limiter) Allow(userID string, now time.Time) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	bucket, exists := l.userBuckets[userID]
	if !exists {
		bucket = &tokenBucket{tokens: l.bucketCapacity, lastRefillTime: now}
		l.userBuckets[userID] = bucket
	}

	elapsed := now.Sub(bucket.lastRefillTime)
	timePerToken := time.Minute / time.Duration(l.refillPerMinute)

	// Protects against negative elapsed time due to clock adjustments
	// out of order call gets no refill, but still consumes a token if available
	if elapsed > 0 {
		tokensToAdd := int(elapsed / timePerToken)
		bucket.tokens += tokensToAdd
		bucket.lastRefillTime = bucket.lastRefillTime.Add(time.Duration(tokensToAdd) * timePerToken)
	}

	if bucket.tokens >= l.bucketCapacity {
		bucket.tokens = l.bucketCapacity
		bucket.lastRefillTime = now
	}

	if bucket.tokens >= 1 {
		bucket.tokens -= 1
		return true, nil
	}
	return false, nil
}
