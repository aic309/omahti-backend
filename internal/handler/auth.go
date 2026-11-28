package handler

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"omahti-backend/internal/auth"
	"omahti-backend/internal/middleware"
	"omahti-backend/internal/models"
	"omahti-backend/internal/repository"
)

const minPasswordLength = 8

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string `json:"name"`
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}

	name := strings.TrimSpace(in.Name)
	email := strings.ToLower(strings.TrimSpace(in.Email))

	if runeCount(name) < 2 || runeCount(name) > 100 {
		writeError(w, http.StatusBadRequest, "name must be between 2 and 100 characters")
		return
	}
	if !validEmail(email) {
		writeError(w, http.StatusBadRequest, "email is not valid")
		return
	}
	if runeCount(in.Password) < minPasswordLength {
		writeError(w, http.StatusBadRequest, "password must be at least 8 characters")
		return
	}
	if len(in.Password) > auth.MaxPasswordBytes {
		writeError(w, http.StatusBadRequest, "password must be at most 72 bytes")
		return
	}

	hash, err := auth.HashPassword(in.Password, h.BcryptCost)
	if err != nil {
		serverError(w, r, err)
		return
	}

	user, err := h.Users.Create(r.Context(), name, email, hash, models.RoleUser)
	if errors.Is(err, repository.ErrDuplicate) {
		writeError(w, http.StatusConflict, "email is already registered")
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"message": "registration successful",
		"user":    user,
	})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}

	email := strings.ToLower(strings.TrimSpace(in.Email))

	user, err := h.Users.FindByEmail(r.Context(), email)
	switch {
	case errors.Is(err, repository.ErrNotFound):
		writeError(w, http.StatusUnauthorized, "email or password is wrong")
		return
	case err != nil:
		serverError(w, r, err)
		return
	}

	if !auth.CheckPassword(user.PasswordHash, in.Password) {
		writeError(w, http.StatusUnauthorized, "email or password is wrong")
		return
	}

	token, expiresAt, err := h.Tokens.Issue(user.ID, user.Role)
	if err != nil {
		serverError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"token":      token,
		"expires_at": expiresAt.Format(time.RFC3339),
		"user":       user,
	})
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	userID, ok := middleware.UserID(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "authentication required")
		return
	}

	user, err := h.Users.FindByID(r.Context(), userID)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusUnauthorized, "this account no longer exists")
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"user": user})
}
