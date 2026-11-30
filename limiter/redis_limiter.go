package limiter

import (
	"context"
	"strconv"
	"time"

	"github.com/redis/go-redis/v9"
)

type RedisRateLimiter struct {
	client          *redis.Client
	bucketCapacity  int
	refillPerMinute int
}

func NewRedisRateLimiter(client *redis.Client, bucketCapacity int, refillPerMinute int) *RedisRateLimiter {
	return &RedisRateLimiter{
		client:          client,
		bucketCapacity:  bucketCapacity,
		refillPerMinute: refillPerMinute,
	}
}

func generateBucketKey(userID string) string {
	return "ratelimiter:bucket:user:" + userID
}

func (r *RedisRateLimiter) Allow(userID string, now time.Time) (bool, error) {
	ctx := context.Background()

	key := generateBucketKey(userID)
	fields, err := r.client.HGetAll(ctx, key).Result()
	if err != nil { //Redis error: fail closed"
		return false, err
	}
	var tokens int
	var lastRefill time.Time
	// if bucket does not exist, give user a new bucket
	if len(fields) == 0 {
		tokens = r.bucketCapacity
		lastRefill = now
	} else { // if user has a bucket already
		tokens, err = strconv.Atoi(fields["tokens"])
		if err != nil {
			return false, err
		}
		n, err := strconv.ParseInt(fields["last_refill"], 10, 64)
		if err != nil {
			return false, err
		}
		lastRefill = time.Unix(0, n)
	}
	// lazy refill: calculate how many tokens to add based on time elapsed since last refill
	elapsed := now.Sub(lastRefill)
	timePerToken := time.Minute / time.Duration(r.refillPerMinute)
	if elapsed > 0 {
		tokensToAdd := int(elapsed / timePerToken)
		tokens += tokensToAdd
		lastRefill = lastRefill.Add(time.Duration(tokensToAdd) * timePerToken)
	}
	if tokens >= r.bucketCapacity {
		tokens = r.bucketCapacity
		lastRefill = now
	}
	if tokens >= 1 {
		tokens -= 1
		_, err := r.client.HSet(ctx, key, "tokens", tokens, "last_refill", lastRefill.UnixNano()).Result()
		if err != nil {
			return false, err
		}
		err = r.client.PExpire(ctx, key, time.Duration(r.bucketCapacity)*timePerToken).Err()
		if err != nil {
			return false, err
		}
		return true, nil
	}
	return false, nil
}
