package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"net/http"

	"rate-limiter/limiter"

	"github.com/redis/go-redis/v9"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	bucketCapacity := 100
	refillPerMinute := 100
	ctx := context.Background()
	var rl limiter.RateLimiter
	var limiterType string
	if os.Getenv("LIMITER") == "redis" {
		addr := os.Getenv("REDIS_ADDR")
		if addr == "" {
			addr = "localhost:6379"
		}
		client := redis.NewClient(&redis.Options{Addr: addr})
		if err := client.Ping(ctx).Err(); err != nil {
			slog.Error("redis not available", "err", err)
			os.Exit(1)
		}
		rl = limiter.NewRedisRateLimiter(client, bucketCapacity, refillPerMinute)
		limiterType = "redis"
	} else {
		rl = limiter.NewLimiter(bucketCapacity, refillPerMinute)
		limiterType = "memory"
	}
	slog.Info("limiter selected", "type", limiterType)

	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "OK")
	})

	http.HandleFunc("/limited", func(w http.ResponseWriter, r *http.Request) {
		userID := r.Header.Get("X-User-ID")
		if userID == "" {
			http.Error(w, "Missing X-User-ID header", http.StatusBadRequest)
			return
		}
		now := time.Now()
		allowed, err := rl.Allow(userID, now)
		if err != nil {
			slog.Error("rate limiter failed", "err", err, "user", userID)
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		if !allowed {
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		fmt.Fprintf(w, "Allowed %s with UserID: %s", r.URL.Path, userID)
	})

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	err := http.ListenAndServe(":"+port, nil)
	if err != nil {
		slog.Error("ListenAndServe: ", "err", err)
		os.Exit(1)
	}
}
