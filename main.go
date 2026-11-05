package main

import (
	"fmt"
	"log/slog"
	"os"

	"net/http"
)

func main() {

	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "OK %s", r.URL.Path)
	})

	addr := os.Getenv("PORT")
	if addr == "" {
		addr = "8080"
	}
	err := http.ListenAndServe(":"+addr, nil)
	if err != nil {
		slog.Error("ListenAndServe: ", "err", err)
	}
}
