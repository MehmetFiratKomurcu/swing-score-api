package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/swingscore/swing-score-api/internal/authz"
	"github.com/swingscore/swing-score-api/internal/models"
	"gorm.io/gorm"
)

var (
	divisionTypes         = map[string]bool{"random_partner": true, "fixed_partner": true, "solo": true}
	numberAssignmentModes = map[string]bool{"manual": true, "auto": true}
)

type CompetitionsHandler struct {
	DB *gorm.DB
}

func (h *CompetitionsHandler) ListByEvent(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	eventIDStr := chi.URLParam(r, "eventId")
	eventID, err := uuid.Parse(eventIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid event id")
		return
	}
	if _, err := authz.EventOwnedByUser(h.DB, userID, eventID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusNotFound, "event not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to get event")
		return
	}
	var competitions []models.Competition
	if err := h.DB.Where("event_id = ?", eventID).Order("name ASC").Find(&competitions).Error; err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to list competitions")
		return
	}
	if competitions == nil {
		competitions = []models.Competition{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"competitions": competitions})
}

func (h *CompetitionsHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid competition id")
		return
	}
	comp, err := authz.CompetitionOwnedByUser(h.DB, userID, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusNotFound, "competition not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to get competition")
		return
	}
	writeJSON(w, http.StatusOK, comp)
}

type createCompetitionRequest struct {
	Name                 string `json:"name"`
	DivisionType         string `json:"division_type"`
	NumberAssignmentMode string `json:"number_assignment_mode"`
}

func (h *CompetitionsHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	eventIDStr := chi.URLParam(r, "eventId")
	eventID, err := uuid.Parse(eventIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid event id")
		return
	}
	if _, err := authz.EventOwnedByUser(h.DB, userID, eventID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusNotFound, "event not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to get event")
		return
	}
	var req createCompetitionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		writeJSONError(w, http.StatusBadRequest, "name is required")
		return
	}
	if !divisionTypes[req.DivisionType] {
		writeJSONError(w, http.StatusBadRequest, "division_type must be random_partner, fixed_partner, or solo")
		return
	}
	mode := req.NumberAssignmentMode
	if mode == "" {
		mode = "auto"
	}
	if !numberAssignmentModes[mode] {
		writeJSONError(w, http.StatusBadRequest, "number_assignment_mode must be manual or auto")
		return
	}
	comp := models.Competition{
		EventID:              eventID,
		Name:                 req.Name,
		DivisionType:         req.DivisionType,
		NumberAssignmentMode: mode,
	}
	if err := h.DB.Omit("ID").Create(&comp).Error; err != nil {
		if isUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "competition with this name already exists for this event")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to create competition")
		return
	}
	writeJSON(w, http.StatusCreated, comp)
}

func (h *CompetitionsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid competition id")
		return
	}
	if _, err := authz.CompetitionOwnedByUser(h.DB, userID, id); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusNotFound, "competition not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to get competition")
		return
	}
	res := h.DB.Delete(&models.Competition{}, "id = ?", id)
	if res.Error != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to delete competition")
		return
	}
	if res.RowsAffected == 0 {
		writeJSONError(w, http.StatusNotFound, "competition not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}