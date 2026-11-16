package limiter

import (
	"context"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
)

// Run only this group with: go test -race -run Redis ./limiter/
//
// Isolation: Redis keeps keys between tests and between runs, so every test
// uses its own user ID (t.Name()) or deletes its key before starting.

// helper to start a new redis client
func newTestRedisClient(t *testing.T) *redis.Client {
	t.Helper()
	client := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	if err := client.Ping(context.Background()).Err(); err != nil {
		t.Skipf("redis not available: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

// helper to cleanup the keys after using them in tests
func resetBucket(t *testing.T, userID string, client *redis.Client) {
	t.Helper()
	ctx := context.Background()
	key := generateBucketKey(userID)
	if err := client.Del(ctx, key).Err(); err != nil { // start clean
		t.Fatalf("reset bucket %s: %v", key, err)
	}
	t.Cleanup(func() { client.Del(ctx, key) }) // tidy up after
}

// Two RedisRateLimiter instances pointed at the same Redis act like two servers.
// Send 100 requests for one user, alternating A, B, A, B, one at a time:
// all 100 allowed. The 101st is blocked on either instance.
// Two in-memory Limiters would fail this, allowing 100 each.
func TestRedisSharedAcrossInstances(t *testing.T) {
	redisClientA := newTestRedisClient(t)
	redisClientB := newTestRedisClient(t)
	bucketCapacity := 100
	refillPerMinute := 100
	// dependency injection
	rlA := NewRedisRateLimiter(redisClientA, bucketCapacity, refillPerMinute)
	rlB := NewRedisRateLimiter(redisClientB, bucketCapacity, refillPerMinute)

	now := time.Now()
	user := t.Name()
	resetBucket(t, user, redisClientA) //start clean for each test run
	for i := range 50 {
		allowed, err := rlA.Allow(user, now)
		if err != nil {
			t.Fatalf("request %d on A: unexpected error: %v", 2*i+1, err)
		}
		if !allowed {
			t.Fatalf("Expected allowed, got blocked for req no: %d on server: %s", 2*i+1, "A")
		}
		allowed, err = rlB.Allow(user, now)
		if err != nil {
			t.Fatalf("request %d on B: unexpected error: %v", 2*i+2, err)
		}
		if !allowed {
			t.Fatalf("Expected allowed, got blocked for req no: %d on server: %s", 2*i+2, "B")
		}
	}
	allowed, err := rlA.Allow(user, now)
	if err != nil {
		t.Fatalf("request %d on A: unexpected error: %v", 101, err)
	}
	if allowed {
		t.Fatalf("Expected blocked, got allowed for req no: %d on server: %s", 101, "A")
	}
	allowed, err = rlB.Allow(user, now)
	if err != nil {
		t.Fatalf("request %d on B: unexpected error: %v", 101, err)
	}
	if allowed {
		t.Fatalf("Expected blocked, got allowed for req no: %d on server: %s", 102, "B")
	}
}

// Two users on the same Redis have separate buckets.
// Use up all of user A's 100 tokens: user B still gets 100 allowed,
// then is blocked on the 101st, and user A stays blocked.
func TestRedisSeparateUsers(t *testing.T) {
	t.Skip("TODO")
}

// A bucket's key expires once the bucket would be full again, and the next
// request gets a fresh, full bucket.
// Key expiry runs on Redis's real clock, not the `now` passed to Allow, so use
// a limiter that refills fast (for example capacity 1 at 60 per minute, full
// after 1s), use up its token, wait past the TTL, then check that the key is
// gone and the next request is allowed.
func TestRedisKeyExpiresToFreshBucket(t *testing.T) {
	t.Skip("TODO")
}

// 200 goroutines split across two instances, same user, same `now`:
// exactly 100 allowed.
// EXPECTED TO FAIL in Phase 1C: separate read and write calls let two
// requests both read the last token. Phase 1D's Lua script fixes this.
func TestRedisConcurrentBurstNoOverAllow(t *testing.T) {
	t.Skip("TODO")
}

// Limiter pointed at an address with no Redis (for example localhost:6390):
// Allow returns false AND a non-nil error (fail closed, but honestly).
// The error lets the handler answer 503 and log the cause, so a Redis
// outage is never mistaken for a user who used up their tokens (429).
func TestRedisDownFailsClosed(t *testing.T) {
	t.Skip("TODO")
}
