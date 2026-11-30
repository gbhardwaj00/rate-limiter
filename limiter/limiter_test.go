package limiter

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func exhaust(t *testing.T, l *Limiter, user string, now time.Time, n int) {
	t.Helper()
	for i := range n {
		allowed, err := l.Allow(user, now)
		if err != nil {
			t.Fatalf("%s request %d: unexpected error: %v", user, i+1, err)
		}
		if !allowed {
			t.Fatalf("%s request %d: expected allowed, got blocked", user, i+1)
		}
	}
}

// Allow first 100 requests for a particular user and block the 101st request
func TestAllowsFirst100BlocksNext(t *testing.T) {
	bucketCapacity := 100
	refillPerMinute := 100
	rateLimiter := NewLimiter(bucketCapacity, refillPerMinute)
	now := time.Now()
	exhaust(t, rateLimiter, "user-id-1", now, 100)
	allowed, _ := rateLimiter.Allow("user-id-1", now)
	if allowed {
		t.Fatalf("request 101: expected blocked, got allowed")
	}
}

// User A using all of their tokens does not affect User B
func TestUsersBucketsIndependence(t *testing.T) {
	bucketCapacity := 100
	refillPerMinute := 100
	rateLimiter := NewLimiter(bucketCapacity, refillPerMinute)
	now := time.Now()
	// exhaust first user's requests
	exhaust(t, rateLimiter, "user-id-1", now, 100)
	allowed, _ := rateLimiter.Allow("user-id-1", now)
	if allowed {
		t.Fatalf("request 101: expected blocked, got allowed for user-id-1")
	}
	// check if the behavior is same for second user
	exhaust(t, rateLimiter, "user-id-2", now, 100)
	allowed, _ = rateLimiter.Allow("user-id-2", now)
	if allowed {
		t.Fatalf("request 101: expected blocked, got allowed for user-id-2")
	}
	allowed, _ = rateLimiter.Allow("user-id-1", now)
	if allowed {
		t.Fatalf("user-id-1 should still be blocked after user-id-2's requests")
	}
}

// After bucket is empty, moving clock forward refills tokens
func TestRefillsAfterTime(t *testing.T) {
	bucketCapacity := 100
	refillPerMinute := 100
	rateLimiter := NewLimiter(bucketCapacity, refillPerMinute)
	now := time.Now()
	// exhaust 100 reqs
	exhaust(t, rateLimiter, "user-id-1", now, 100)
	// add 30 seconds and exhaust 50 gained reqs
	later := now.Add(30 * time.Second)
	exhaust(t, rateLimiter, "user-id-1", later, 50)
	// fail if 51st request is allowed after gaining new reqs
	allowed, _ := rateLimiter.Allow(("user-id-1"), later)
	if allowed {
		t.Fatalf("request 51: expected blocked, got allowed for user-id-1")
	}
	// After longer periods such as 10 mins, only 100 requests are allowed
	muchLater := later.Add(10 * time.Minute)
	exhaust(t, rateLimiter, "user-id-1", muchLater, 100)
	allowed, _ = rateLimiter.Allow("user-id-1", muchLater)
	if allowed {
		t.Fatalf("request 101: expected blocked, got allowed for user-id-1")
	}
}

// Test Refill stores leftover time for next request
func TestRefillStoresLeftoverTime(t *testing.T) {
	bucketCapacity := 100
	refillPerMinute := 100
	rateLimiter := NewLimiter(bucketCapacity, refillPerMinute)
	now := time.Now()
	//exhaust 100 reqs
	exhaust(t, rateLimiter, "user-id-1", now, 100)
	// add 900 ms to check if leftover time would be saved for next half token
	t900ms := now.Add(900 * time.Millisecond)
	allowed, _ := rateLimiter.Allow("user-id-1", t900ms)
	if !allowed {
		t.Fatalf("request 101: expected allowed, got blocked for user-id-1 after 900ms")
	}
	allowed, _ = rateLimiter.Allow("user-id-1", t900ms)
	if allowed {
		t.Fatalf("request 102: expected blocked, got allowed for user-id-1 after 900ms")
	}
	t1200ms := now.Add(1200 * time.Millisecond)
	allowed, _ = rateLimiter.Allow("user-id-1", t1200ms)
	if !allowed {
		t.Fatalf("request 103: expected allowed, got blocked for user-id-1 after 1200ms")
	}
	allowed, _ = rateLimiter.Allow("user-id-1", t1200ms)
	if allowed {
		t.Fatalf("request 104: expected blocked, got allowed for user-id-1 after 1200ms")
	}
}

// Test concurrency of requests for two separate users, only 100req/user should be allowed
// run with : go test -race ./...
func TestConcurrentBurstNoOverAllow(t *testing.T) {
	bucketCapacity := 100
	refillPerMinute := 100
	rateLimiter := NewLimiter(bucketCapacity, refillPerMinute)
	var wg sync.WaitGroup
	var countUser1 atomic.Int64
	var countUser2 atomic.Int64
	now := time.Now()
	for range 200 {
		wg.Go(func() {
			allowed, _ := rateLimiter.Allow("user-id-1", now)
			if allowed {
				countUser1.Add(1)
			}
		})
		wg.Go(func() {
			allowed, _ := rateLimiter.Allow("user-id-2", now)
			if allowed {
				countUser2.Add(1)
			}
		})
	}
	wg.Wait()
	if countUser1.Load() != 100 {
		t.Errorf("Concurrency logic failed for user-id-1, expected 100 passed requests, got %d", countUser1.Load())
	}
	if countUser2.Load() != 100 {
		t.Errorf("Concurrency logic failed for user-id-2, expected 100 passed requests, got %d", countUser2.Load())
	}
}
