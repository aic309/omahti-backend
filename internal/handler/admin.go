package handler

import (
	"errors"
	"net/http"

	"omahti-backend/internal/middleware"
	"omahti-backend/internal/models"
	"omahti-backend/internal/repository"
)

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	page, perPage, offset := pageParams(r)

	users, total, err := h.Users.List(r.Context(), perPage, offset)
	if err != nil {
		serverError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"users":    users,
		"page":     page,
		"per_page": perPage,
		"total":    total,
	})
}

func (h *Handler) UpdateUserRole(w http.ResponseWriter, r *http.Request) {
	id, ok := idFromPath(r, "id")
	if !ok {
		writeError(w, http.StatusBadRequest, "user id must be a positive number")
		return
	}

	var in struct {
		Role string `json:"role"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if !models.ValidRole(in.Role) {
		writeError(w, http.StatusBadRequest, `role must be "user" or "admin"`)
		return
	}

	if actorID, ok := middleware.UserID(r.Context()); ok && actorID == id && in.Role != models.RoleAdmin {
		writeError(w, http.StatusBadRequest, "you cannot remove your own admin role")
		return
	}

	user, err := h.Users.UpdateRole(r.Context(), id, in.Role)
	if errors.Is(err, repository.ErrNotFound) {
		writeError(w, http.StatusNotFound, "user not found")
		return
	}
	if err != nil {
		serverError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"message": "role updated",
		"user":    user,
	})
}
