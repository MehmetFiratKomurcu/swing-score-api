package handlers

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/swingscore/swing-score-api/internal/authctx"
	"github.com/swingscore/swing-score-api/internal/authz"
	"github.com/swingscore/swing-score-api/internal/models"
	"gorm.io/gorm"
)

func requireUserID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	uid, ok := authctx.UserID(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized")
		return uuid.Nil, false
	}
	return uid, true
}

// requireCompetitionForUser loads the competition from URL param competitionId and ensures the parent event belongs to the user.
func requireCompetitionForUser(w http.ResponseWriter, r *http.Request, db *gorm.DB) (*models.Competition, bool) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return nil, false
	}
	compIDStr := chi.URLParam(r, "competitionId")
	compID, err := uuid.Parse(compIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid competition id")
		return nil, false
	}
	comp, err := authz.CompetitionOwnedByUser(db, userID, compID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusNotFound, "competition not found")
			return nil, false
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to get competition")
		return nil, false
	}
	return comp, true
}
