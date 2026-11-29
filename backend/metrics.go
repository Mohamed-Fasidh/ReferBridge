package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"net/http"
	"os"
	"runtime"
	"strings"
	"time"
)

// metrics exposes aggregate operational values only. It is disabled unless a
// separate long bearer token is configured; session tokens do not grant access.
func metrics(w http.ResponseWriter, r *http.Request) {
	configured := os.Getenv("METRICS_TOKEN")
	if len(configured) < 32 {
		http.NotFound(w, r)
		return
	}
	header := r.Header.Get("Authorization")
	provided := strings.TrimPrefix(header, "Bearer ")
	want, got := sha256.Sum256([]byte(configured)), sha256.Sum256([]byte(provided))
	if !strings.HasPrefix(header, "Bearer ") || subtle.ConstantTimeCompare(want[:], got[:]) != 1 {
		w.Header().Set("WWW-Authenticate", "Bearer")
		fail(w, http.StatusUnauthorized, "Monitoring authentication required")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	stats := db.Stats()
	var pending, processing, sent, dead int64
	err := db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE status='pending'), count(*) FILTER (WHERE status='processing'), count(*) FILTER (WHERE status='sent'), count(*) FILTER (WHERE status='dead') FROM email_queue`).Scan(&pending, &processing, &sent, &dead)
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	fmt.Fprint(w, "# HELP referbridge_database_up Whether the queue query succeeded.\n# TYPE referbridge_database_up gauge\n")
	if err != nil {
		fmt.Fprint(w, "referbridge_database_up 0\n")
	} else {
		fmt.Fprint(w, "referbridge_database_up 1\n# HELP referbridge_email_queue_messages Number of queued email records by status.\n# TYPE referbridge_email_queue_messages gauge\n")
		fmt.Fprintf(w, "referbridge_email_queue_messages{status=\"pending\"} %d\nreferbridge_email_queue_messages{status=\"processing\"} %d\nreferbridge_email_queue_messages{status=\"sent\"} %d\nreferbridge_email_queue_messages{status=\"dead\"} %d\n", pending, processing, sent, dead)
	}
	fmt.Fprintf(w, "# HELP referbridge_database_connections Open database pool connections.\n# TYPE referbridge_database_connections gauge\nreferbridge_database_connections %d\n# HELP referbridge_goroutines Current process goroutines.\n# TYPE referbridge_goroutines gauge\nreferbridge_goroutines %d\n", stats.OpenConnections, runtime.NumGoroutine())
}
