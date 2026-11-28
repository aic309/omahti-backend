package handler

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"omahti-backend/internal/auth"
	"omahti-backend/internal/middleware"
	"omahti-backend/internal/repository"
)

type Handler struct {
	Users      *repository.UserRepo
	Tokens     *auth.TokenManager
	Pool       *pgxpool.Pool
	BcryptCost int
}

func (h *Handler) Routes(allowedOrigins []string) http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("GET /api/health", h.Health)
	mux.HandleFunc("POST /api/auth/register", h.Register)
	mux.HandleFunc("POST /api/auth/login", h.Login)

	authenticated := func(pattern string, fn http.HandlerFunc) {
		mux.Handle(pattern, middleware.RequireAuth(h.Tokens, fn))
	}
	authenticated("GET /api/me", h.Me)

	adminOnly := func(pattern string, fn http.HandlerFunc) {
		mux.Handle(pattern, middleware.RequireAuth(h.Tokens, middleware.RequireAdmin(fn)))
	}
	adminOnly("GET /api/admin/users", h.ListUsers)
	adminOnly("PATCH /api/admin/users/{id}/role", h.UpdateUserRole)

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "endpoint not found")
	})

	return middleware.CORS(allowedOrigins, mux)
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	if err := h.Pool.Ping(ctx); err != nil {
		log.Printf("health check: database unreachable: %v", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{
			"status":   "degraded",
			"database": "unreachable",
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{
		"status":   "ok",
		"database": "ok",
	})
}
