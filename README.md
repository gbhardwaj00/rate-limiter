# rate-limiter

A rate limiter service in Go, built step by step: first a single-process token bucket, then a distributed version that shares state across server instances through Redis.

> **Status: work in progress.** The in-memory token bucket limiter is done, tested, and measured. The Redis-backed limiter is in progress.

## What works today

- **Token bucket rate limiter** (`limiter/limiter.go`): one bucket per user ID, 100 requests per minute.
  - **Lazy refill:** tokens are added on each request based on elapsed time, with no background timer.
  - **No lost time:** time worth less than one token carries over to the next refill.
  - **Capacity cap:** when the bucket is full, the refill clock resets, so idle time can't be banked.
  - **Concurrency-safe:** one mutex guards the bucket map and every check-and-take step.
- **HTTP server** with two endpoints:
  - `GET /health` returns `OK`.
  - `GET /limited` reads the user from the `X-User-ID` header. It returns `200` when allowed, `429` when the user's bucket is empty, and `400` if the header is missing.
- **Structured JSON logging** with `log/slog`, and the port read from the `PORT` environment variable (default `8080`).
- **CI** on every push: build, `go vet`, and `go test -race`.

## Running it

Requirements: Go 1.27+, and Docker for Redis and Postgres.

```bash
# start Redis and Postgres
docker compose up -d

# run the server
go run .

# in another terminal
curl localhost:8080/health
curl -H "X-User-ID: alice" localhost:8080/limited
```

Watch the limiter work: send 101 requests for one user, then count the status codes:

```bash
for i in $(seq 1 101); do
  curl -s -o /dev/null -w "%{http_code}\n" -H "X-User-ID: alice" localhost:8080/limited
done | sort | uniq -c
#  100 200
#    1 429
```

## Tests

```bash
go test -race ./...                      # everything
go test -race -run Redis -v ./limiter/   # Redis limiter tests only
```

The in-memory limiter tests cover:

- the first 100 requests allowed, the 101st blocked
- users with independent buckets
- refill after time, and the cap after a long idle period
- leftover partial-token time carried to the next refill
- a concurrent burst: 200 goroutines across two users, exactly 100 allowed each

The Redis tests need a running Redis (`docker compose up -d redis`) and are skipped when one isn't available.

## Measurements

Measured locally with [`hey`](https://github.com/rakyll/hey). Each workload was run 3 to 4 times in the same session.

| Workload | `/health` (no limiter) | `/limited` (in-memory limiter) |
|---|---|---|
| `hey -z 10s -c 10`, throughput | about 90,600 req/s | about 89,500 req/s |
| p50 / p95 / p99 | 0.1 / 0.2 / 0.2 ms | 0.1 / 0.2 / 0.2 ms |
| Burst of 200 concurrent requests for one user | n/a | **100 allowed, 100 blocked** |
| Wrongly allowed, across about 3.6M requests | n/a | **0** |

The roughly 1% throughput difference is within run-to-run variation. Both endpoints top out at about 90k req/s, so the HTTP stack and the load generator are the limit, not the limiter.

## Next steps

- **Redis-backed limiter** *(in progress):* bucket state shared across server instances, so N servers still allow 100 requests per user, not N × 100.
- **Atomic check-and-take:** a Redis Lua script, so concurrent requests on different instances can't both take the last token.
- **`Retry-After` on 429 responses**, and a load test of the finished limiter.

## Design notes

- **Rate limit key:** the user ID, not the IP address, because many users can share one IP.
- **Redis limiter API (in progress):** `Allow` returns `(bool, error)`, so a Redis outage can be answered with a `503` plus a log entry, never a misleading `429`. It fails closed: requests are blocked when the limiter can't decide.
- **Why Redis:** each server process has its own in-memory map, so N servers would allow N × 100 requests per user. A shared Redis gives every instance one view of the bucket.
