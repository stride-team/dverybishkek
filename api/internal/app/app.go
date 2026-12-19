// Package app wires config, store, public API and admin into one http.Handler.
package app

import (
	"log/slog"
	"net/http"
	"time"

	"gaus/api/internal/admin"
	"gaus/api/internal/api"
	"gaus/api/internal/config"
	"gaus/api/internal/store"
)

type App struct {
	Handler http.Handler
	API     *api.Server
	Admin   *admin.Admin
}

func New(cfg *config.Config, st *store.Store, log *slog.Logger) *App {
	mux := http.NewServeMux()
	a := api.New(cfg, st, log)
	a.Register(mux)
	ad := admin.New(cfg, st, log)
	ad.Register(mux)
	return &App{Handler: logging(log, mux), API: a, Admin: ad}
}

type rec struct {
	http.ResponseWriter
	status int
}

func (r *rec) WriteHeader(c int) { r.status = c; r.ResponseWriter.WriteHeader(c) }

// logging records method, path (no query string: preview tokens live there), status and duration.
func logging(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rw := &rec{ResponseWriter: w, status: 200}
		defer func() {
			if p := recover(); p != nil {
				log.Error("panic", "path", r.URL.Path, "panic", p)
				if rw.status == 200 {
					http.Error(w, "internal error", 500)
				}
			}
			if r.URL.Path != "/api/v1/health" {
				log.Info("req", "m", r.Method, "path", r.URL.Path, "status", rw.status, "ms", time.Since(start).Milliseconds())
			}
		}()
		next.ServeHTTP(rw, r)
	})
}
