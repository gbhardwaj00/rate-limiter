package main

import (
	"fmt"
	"log/slog"
	"os"
	"time"

	"net/http"

	"rate-limiter/limiter"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	bucketCapacity := 100
	refillPerMinute := 100
	rl := limiter.NewLimiter(bucketCapacity, refillPerMinute)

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
		if !rl.Allow(userID, now) {
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		fmt.Fprintf(w, "Allowed %s with UserID: %v", r.URL.Path, userID)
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
