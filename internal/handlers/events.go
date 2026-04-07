package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/swingscore/swing-score-api/internal/authz"
	"github.com/swingscore/swing-score-api/internal/models"
	"gorm.io/gorm"
)

type EventsHandler struct {
	DB *gorm.DB
}

func (h *EventsHandler) List(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	var events []models.Event
	if err := h.DB.Where("user_id = ?", userID).Order("year DESC, name ASC").Find(&events).Error; err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to list events")
		return
	}
	if events == nil {
		events = []models.Event{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"events": events})
}

func (h *EventsHandler) GetByID(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid event id")
		return
	}
	event, err := authz.EventOwnedByUser(h.DB, userID, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusNotFound, "event not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to get event")
		return
	}
	writeJSON(w, http.StatusOK, event)
}

type createEventRequest struct {
	Name string `json:"name"`
	Year int    `json:"year"`
}

func (h *EventsHandler) Create(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	var req createEventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		writeJSONError(w, http.StatusBadRequest, "name is required")
		return
	}
	if req.Year < 1900 || req.Year > 2100 {
		writeJSONError(w, http.StatusBadRequest, "year must be between 1900 and 2100")
		return
	}
	uid := userID
	event := models.Event{UserID: &uid, Name: req.Name, Year: req.Year}
	if err := h.DB.Omit("ID").Create(&event).Error; err != nil {
		if isUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "event with this name and year already exists")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to create event")
		return
	}
	writeJSON(w, http.StatusCreated, event)
}

type updateEventRequest struct {
	Name *string `json:"name"`
	Year *int    `json:"year"`
}

func (h *EventsHandler) Update(w http.ResponseWriter, r *http.Request) {
	userID, ok := requireUserID(w, r)
	if !ok {
		return
	}
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid event id")
		return
	}
	var req updateEventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	event, err := authz.EventOwnedByUser(h.DB, userID, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusNotFound, "event not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to get event")
		return
	}
	updates := make(map[string]interface{})
	if req.Name != nil {
		if *req.Name == "" {
			writeJSONError(w, http.StatusBadRequest, "name cannot be empty")
			return
		}
		updates["name"] = *req.Name
	}
	if req.Year != nil {
		if *req.Year < 1900 || *req.Year > 2100 {
			writeJSONError(w, http.StatusBadRequest, "year must be between 1900 and 2100")
			return
		}
		updates["year"] = *req.Year
	}
	if len(updates) == 0 {
		writeJSON(w, http.StatusOK, event)
		return
	}
	if err := h.DB.Model(&event).Updates(updates).Error; err != nil {
		if isUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "event with this name and year already exists")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to update event")
		return
	}
	if err := h.DB.First(&event, "id = ?", id).Error; err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to get updated event")
		return
	}
	writeJSON(w, http.StatusOK, event)
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

// isUniqueViolation checks for PostgreSQL unique constraint violation (23505).
func isUniqueViolation(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "23505") || strings.Contains(msg, "duplicate key") || strings.Contains(msg, "unique constraint")
}
