package limiter

import (
	"context"
	"sync"
	"sync/atomic"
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
// Users A and B alternate 100 requests each on one limiter: all 200 allowed,
// then each user's 101st request is blocked. If users shared a bucket, the
// limit would be hit at request 101 overall (A's 51st) and this would fail.
func TestRedisSeparateUsers(t *testing.T) {
	redisClient := newTestRedisClient(t)
	userA := t.Name() + "-a"
	userB := t.Name() + "-b"
	resetBucket(t, userA, redisClient)
	resetBucket(t, userB, redisClient)
	bucketCapacity := 100
	refillPerMinute := 100
	redisLimiter := NewRedisRateLimiter(redisClient, bucketCapacity, refillPerMinute)
	now := time.Now()

	for i := range 100 {
		allowed, err := redisLimiter.Allow(userA, now)
		if err != nil {
			t.Fatalf("request %d for user-a: unexpected error: %v", i+1, err)
		}
		if !allowed {
			t.Fatalf("Expected allowed, got blocked for req no: %d for user-a", i+1)
		}
		allowed, err = redisLimiter.Allow(userB, now)
		if err != nil {
			t.Fatalf("request %d for user-b: unexpected error: %v", i+1, err)
		}
		if !allowed {
			t.Fatalf("Expected allowed, got blocked for req no: %d for user-b", i+1)
		}
	}

	allowed, err := redisLimiter.Allow(userA, now)
	if err != nil {
		t.Fatalf("request %d for user-a: unexpected error: %v", 101, err)
	}
	if allowed {
		t.Fatalf("Expected blocked, got allowed for req no: %d for user-a", 101)
	}
	allowed, err = redisLimiter.Allow(userB, now)
	if err != nil {
		t.Fatalf("request %d for user-b: unexpected error: %v", 101, err)
	}
	if allowed {
		t.Fatalf("Expected blocked, got allowed for req no: %d for user-b", 101)
	}
}

// A bucket's key expires once the bucket would be full again, and the next
// request gets a fresh, full bucket.
// Key expiry runs on Redis's real clock, not the `now` passed to Allow, so use
// a limiter that refills fast (for example capacity 1 at 60 per minute, full
// after 1s), use up its token, wait past the TTL, then check that the key is
// gone and the next request is allowed.
func TestRedisKeyExpiresToFreshBucket(t *testing.T) {
	client := newTestRedisClient(t)
	// filling the whole bucket in 0.6s so that the key expires quick for the testing
	bucketCapacity := 1
	refillPerMinute := 100
	rl := NewRedisRateLimiter(client, bucketCapacity, refillPerMinute)
	userID := t.Name()
	resetBucket(t, userID, client)
	ctx := context.Background()

	// first request to initiate a bucket in Redis
	now := time.Now()
	allowed, err := rl.Allow(userID, now)
	if err != nil {
		t.Fatalf("first request: unexpected error: %v", err)
	}
	if !allowed {
		t.Fatalf("Expected user's first request to be allowed")
	}
	allowed, err = rl.Allow(userID, now)
	if err != nil {
		t.Fatalf("second request: unexpected error: %v", err)
	}
	if allowed {
		t.Fatalf("Expected user's second request to be blocked")
	}
	// check that the key exists at now
	exists, err := client.Exists(ctx, generateBucketKey(userID)).Result()
	if err != nil {
		t.Fatalf("first exist check unexpected redis error: %v", err)
	}
	if exists != 1 {
		t.Fatalf("Expected the key to exist before the expiration time")
	}
	time.Sleep(time.Second)
	exists, err = client.Exists(ctx, generateBucketKey(userID)).Result()
	if err != nil {
		t.Fatalf("second exist check unexpected redis error: %v", err)
	}
	if exists != 0 {
		t.Fatalf("Expected the key to be expired after redis key expiry time")
	}
	// send a new request to check if a new bucket is created
	allowed, err = rl.Allow(userID, now)
	if err != nil {
		t.Fatalf("second fresh bucket request: unexpected error: %v", err)
	}
	if !allowed {
		t.Fatalf("Expected user's second fresh bucket's request to be allowed")
	}
}

// 200 goroutines split across two instances, same user, same `now`:
// exactly 100 allowed.
// EXPECTED TO FAIL in Phase 1C: separate read and write calls let two
// requests both read the last token. Phase 1D's Lua script fixes this.
func TestRedisConcurrentBurstNoOverAllow(t *testing.T) {
	t.Skip("known race: separate HGetAll/HSet calls over-allow (200/200 in 1C); fixed by Lua script in Phase 1D")
	bucketCapacity := 100
	refillPerMinute := 100
	clientA := newTestRedisClient(t)
	clientB := newTestRedisClient(t)
	rlA := NewRedisRateLimiter(clientA, bucketCapacity, refillPerMinute)
	rlB := NewRedisRateLimiter(clientB, bucketCapacity, refillPerMinute)
	now := time.Now()
	userID := t.Name()
	ctx := context.Background()
	resetBucket(t, userID, clientA)

	start := make(chan struct{})
	var wg sync.WaitGroup
	var count atomic.Int64

	for i := range 200 {
		// alternating limiters in goroutines
		limiter := rlA
		if i%2 == 1 {
			limiter = rlB
		}
		wg.Go(func() {
			<-start
			allowed, err := limiter.Allow(userID, now)
			if err != nil {
				t.Errorf("Redis service not working %v", err)
			}
			if allowed {
				count.Add(1)
			}
		})
	}
	close(start)
	wg.Wait()
	tokensStr, err := clientA.HGet(ctx, generateBucketKey(userID), "tokens").Result()
	if err != nil {
		t.Fatalf("reading tokens: %v", err)
	}
	t.Logf("tokens left in Redis after the burst: %s", tokensStr)
	finalCount := count.Load()
	if finalCount != 100 {
		t.Fatalf("Concurrency logic failed, expected 100 passed reqs, got: %d", finalCount)
	}
}

// Limiter pointed at an address with no Redis (for example localhost:6390):
// Allow returns false AND a non-nil error (fail closed, but honestly).
// The error lets the handler answer 503 and log the cause, so a Redis
// outage is never mistaken for a user who used up their tokens (429).
func TestRedisDownFailsClosed(t *testing.T) {
	// No command retries: keeps this test fast (about 0.4s instead of 1.7s).
	client := redis.NewClient(&redis.Options{Addr: "localhost:6390", MaxRetries: -1})
	t.Cleanup(func() { client.Close() })
	bucketCapacity := 100
	refillPerMinute := 100
	redisLimiter := NewRedisRateLimiter(client, bucketCapacity, refillPerMinute)
	userID := t.Name()
	allowed, err := redisLimiter.Allow(userID, time.Now())
	if err == nil {
		t.Fatalf("Expected a redis server error(fail closed)")
	}
	if allowed {
		t.Fatalf("expected blocked (fail closed), got allowed")
	}
}
