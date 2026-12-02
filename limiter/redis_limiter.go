package limiter

import (
	"context"
	_ "embed"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed token_bucket.lua
var tokenBucketLua string
var bucketScript = redis.NewScript(tokenBucketLua)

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
	res, err := bucketScript.Run(ctx, r.client, []string{key}, r.bucketCapacity, r.refillPerMinute, now.UnixMilli()).Result()
	if err != nil { // Redis error: fail closed
		return false, err
	}
	list, ok := res.([]interface{})
	if !ok || len(list) != 2 {
		return false, fmt.Errorf("unexpected script result: %v", res)
	}
	allowed, ok := list[0].(int64)
	if !ok {
		return false, fmt.Errorf("unexpected script result: %v", res)
	}
	_, ok = list[1].(int64)
	if !ok {
		return false, fmt.Errorf("unexpected script result: %v", res)
	}
	return allowed == 1, nil
}
