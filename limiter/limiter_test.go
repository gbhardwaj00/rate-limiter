package limiter

import (
	"testing"
	"time"
)

// Allow first 100 requests for a particular user and block the 101st request
func TestAllowsFirst100BlocksNext(t *testing.T) {
	bucketCapacity := 100
	refillPerMinute := 100
	rateLimiter := NewLimiter(bucketCapacity, refillPerMinute)
	now := time.Now()
	for i := 0; i < 100; i++ {
		allowed := rateLimiter.Allow("user-id-1", now)
		if !allowed {
			t.Fatalf("request %d: expected allowed, got blocked", i+1)
		}
	}
	if rateLimiter.Allow("user-id-1", now) {
		t.Fatalf("request 101: expected blocked, got allowed")
	}
}

// User A using all of their tokens does not affect User B
func TestUsersBucketsIndependence(t *testing.T) {
	t.Skip("TODO")
}

// After bucket is empty, moving clock forward refills tokens
func TestRefillsAfterTime(t *testing.T) {
	t.Skip("TODO")
}

// Test concurrency of requests for one user, only 100 should be allowed
// run with : go test -race ./...
func TestConcurrentBurstNoOverAllow(t *testing.T) {
	t.Skip("TODO")
}
