package limiter

import (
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
	return false, nil
}

