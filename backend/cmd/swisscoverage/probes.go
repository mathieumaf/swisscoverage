package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"
)

// How long the readiness probe waits for the database.
const probeTimeout = 2 * time.Second

// pinger is what the readiness probe asks: *store.Store is one.
type pinger interface {
	Ping(ctx context.Context) error
}

// withProbes answers the probes of Kubernetes, or of whatever runs the API,
// and passes every other request to next. They are outside /v1 and outside
// the contract: they say how the program is, not what OFCOM publishes.
//
//   - GET /livez answers 200 while the program answers at all.
//   - GET /readyz answers 200 when the database answers too, and 503 when it
//     does not, without saying why: the reason goes to the log.
//
// Their answers are never cached.
func withProbes(next http.Handler, database pinger, logger *slog.Logger) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			next.ServeHTTP(w, r)
			return
		}
		switch r.URL.Path {
		case "/livez":
			probeAnswer(w, http.StatusOK, "ok")
		case "/readyz":
			ctx, cancel := context.WithTimeout(r.Context(), probeTimeout)
			defer cancel()
			if err := database.Ping(ctx); err != nil {
				logger.Warn("the database does not answer", "error", err)
				probeAnswer(w, http.StatusServiceUnavailable, "the database does not answer")
				return
			}
			probeAnswer(w, http.StatusOK, "ok")
		default:
			next.ServeHTTP(w, r)
		}
	})
}

func probeAnswer(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	w.Write([]byte(text + "\n"))
}
