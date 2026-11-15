package limiter

import "testing"

// Redis limiter tests need a running Redis (docker compose up -d redis).
// Run only this group with: go test -race -run Redis ./limiter/
//
// Isolation: Redis keeps keys between tests and between runs, so every test
// uses its own user ID (t.Name()) or deletes its key before starting.

// Two RedisLimiter instances pointed at the same Redis act like two servers.
// Send 100 requests for one user, alternating A, B, A, B, one at a time:
// all 100 allowed. The 101st is blocked on either instance.
// Sequential on purpose: this checks shared state only, not atomicity.
// Two in-memory Limiters would fail this, allowing 100 each.
func TestRedisSharedAcrossInstances(t *testing.T) {
	t.Skip("TODO")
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
// Allow blocks every request (fail closed).
// Decide first whether Allow returns (bool, error); if so, also check that
// the error is non-nil, so an outage is distinguishable from an empty bucket.
func TestRedisDownFailsClosed(t *testing.T) {
	t.Skip("TODO")
}
