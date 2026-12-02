# rate-limiter

A token bucket rate limiter service in Go, with two interchangeable backends: an in-memory limiter for a single process, and a Redis limiter that enforces one shared limit across server instances using an atomic Lua script.

> **Status:** both limiters work, are tested in CI, and have been measured. Remaining work is listed under [Next steps](#next-steps).

## How it works

Each user ID gets a bucket of 100 tokens that refills at 100 tokens per minute. Every request takes one token, and an empty bucket means the request is blocked.

- **Lazy refill:** tokens are added on each request based on elapsed time, with no background timer.
- **No lost time:** time worth less than one token carries over to the next refill.
- **Capacity cap:** when the bucket is full, the refill clock resets, so idle time can't be banked.

| | In-memory (`limiter/limiter.go`) | Redis (`limiter/redis_limiter.go`) |
|---|---|---|
| Where buckets live | a map inside the process | a Redis hash per user |
| What makes it atomic | a mutex | a Lua script (`limiter/token_bucket.lua`) |
| Shared across servers | no | yes |
| Idle buckets | kept until restart | expire once they would be full again |

Both satisfy one interface, so the HTTP handler doesn't know which one it has:

```go
type RateLimiter interface {
	Allow(userID string, now time.Time) (bool, error)
}
```

### Endpoints

- `GET /health` returns `OK`.
- `GET /limited` identifies the user by the `X-User-ID` header:

| Status | Meaning |
|---|---|
| `200` | allowed |
| `400` | the `X-User-ID` header is missing |
| `429` | the user's bucket is empty |
| `503` | the limiter could not decide, for example because Redis is down |

## Running it

Requires Go 1.27+. The Redis limiter also needs Docker, or any Redis you can reach.

```bash
# in-memory limiter (default)
go run .

# Redis limiter
docker compose up -d redis
LIMITER=redis go run .
```

| Variable | Default | Purpose |
|---|---|---|
| `LIMITER` | `memory` | set to `redis` to use the Redis limiter |
| `REDIS_ADDR` | `localhost:6379` | Redis address, used when `LIMITER=redis` |
| `PORT` | `8080` | HTTP port |

Send 101 requests for one user and count the status codes:

```bash
for i in $(seq 1 101); do
  curl -s -o /dev/null -w "%{http_code}\n" -H "X-User-ID: alice" localhost:8080/limited
done | sort | uniq -c
#  100 200
#    1 429
```

## Tests

```bash
go test -race -count=1 -v ./...
```

- **In-memory:** the 100-request limit, independent users, refill and cap over time, leftover time, and a concurrent burst of 400 goroutines across two users.
- **Redis:** one limit shared by two limiter instances, independent users, key expiry, failing closed when Redis is unreachable, and a burst of 200 goroutines across two instances that must allow exactly 100.

The Redis tests that need a server are skipped when none is running on `localhost:6379`. CI starts a Redis service, so they run on every push.

## Measurements

Measured on one laptop with [`hey`](https://github.com/rakyll/hey), three runs per workload, one user:

- **Steady:** `hey -z 10s -c 10`. Starting from a full bucket, the correct count is about 116 allowed: 100 plus about 16 refilled in 10 seconds.
- **Burst:** `hey -n 200 -c 200`. The correct count is 100 allowed.

| | In-memory | Redis, separate commands | Redis, Lua script |
|---|---|---|---|
| Steady, allowed | 115 (from a full bucket) | **539, 587, 617** | 116, 116, 116 |
| Burst, allowed | 100, 100, 100 | **200, 200, 200** | 100, 100, 100 |
| Steady throughput | about 106,500 req/s | about 26,100 req/s | about 25,300 req/s |
| Steady p50 / p99 | 0.1 / 0.2 ms | 0.4 / 0.6 to 0.8 ms | 0.4 / 0.6 to 0.7 ms |
| Burst p50 | 4.7 to 5.7 ms | 12.9 to 27.7 ms | 6.0 to 16.5 ms |

- **The race:** the first Redis version read the bucket, decided in Go, then wrote it back as separate commands. Concurrent requests read the same token count, so it allowed about five times the limit with only 10 clients. Moving the whole decision into one Lua script fixed that.
- **The cost of sharing state:** the Redis limiter has about a quarter of the in-memory throughput in this setup, because every request makes a network round trip.
- **Two servers, one limit:** two server processes sharing one Redis got 200 requests each at the same time for one user. One allowed 34 and the other 66, exactly 100 in total.
- **Caveat:** the Lua runs were on a different day from the other two columns, so treat small speed differences between the Redis versions as noise.

## Design notes

- **Key:** the user ID rather than the IP address, because many users can share one IP.
- **Fail closed:** `Allow` returns `(bool, error)`, so a Redis outage becomes a `503` and a log entry instead of a misleading `429`.
- **Expiry:** a bucket's TTL is the time to refill from empty. An expired key and a full bucket mean the same thing, so expiry never gives a user tokens early.
- **Milliseconds in Lua:** Redis Lua numbers are doubles, which cannot hold nanosecond timestamps exactly.

## Known limitations

- **Slow failure:** with Redis down, a request took about two seconds to get its `503`, because the client retries with its default settings.
- **Clock skew:** each server passes its own clock to the script, so servers with different clocks refill slightly differently.
- **Rounding:** time per token is rounded down to a whole millisecond in the script, so rates that don't divide 60,000 evenly run very slightly fast.

## Next steps

- `Retry-After` on `429` responses
- A configurable limit, instead of 100 per minute in code
- A final load test of the finished limiter
