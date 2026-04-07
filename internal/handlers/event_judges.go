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

type EventJudgesHandler struct {
	DB *gorm.DB
}

func (h *EventJudgesHandler) List(w http.ResponseWriter, r *http.Request) {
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
	var judges []models.Judge
	if err := h.DB.Where("event_id = ?", eventID).Order("name ASC").Find(&judges).Error; err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to list judges")
		return
	}
	if judges == nil {
		judges = []models.Judge{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"judges": judges})
}

func (h *EventJudgesHandler) Create(w http.ResponseWriter, r *http.Request) {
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
	var req struct {
		Name  string `json:"name"`
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		writeJSONError(w, http.StatusBadRequest, "name is required")
		return
	}
	judge := models.Judge{EventID: eventID, Name: req.Name, Email: req.Email}
	if err := h.DB.Omit("ID").Create(&judge).Error; err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to create judge")
		return
	}
	writeJSON(w, http.StatusCreated, judge)
}

func (h *EventJudgesHandler) Update(w http.ResponseWriter, r *http.Request) {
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
	judgeIDStr := chi.URLParam(r, "judgeId")
	judgeID, err := uuid.Parse(judgeIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid judge id")
		return
	}
	var judge models.Judge
	if err := h.DB.First(&judge, "id = ? AND event_id = ?", judgeID, eventID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusNotFound, "judge not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to get judge")
		return
	}
	var req struct {
		Name  *string `json:"name"`
		Email *string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name != nil {
		judge.Name = *req.Name
	}
	if req.Email != nil {
		judge.Email = *req.Email
	}
	if judge.Name == "" {
		writeJSONError(w, http.StatusBadRequest, "name cannot be empty")
		return
	}
	if err := h.DB.Model(&judge).Updates(map[string]interface{}{"name": judge.Name, "email": judge.Email}).Error; err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to update judge")
		return
	}
	writeJSON(w, http.StatusOK, judge)
}

func (h *EventJudgesHandler) Delete(w http.ResponseWriter, r *http.Request) {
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
	judgeIDStr := chi.URLParam(r, "judgeId")
	judgeID, err := uuid.Parse(judgeIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid judge id")
		return
	}
	res := h.DB.Where("id = ? AND event_id = ?", judgeID, eventID).Delete(&models.Judge{})
	if res.Error != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to delete judge")
		return
	}
	if res.RowsAffected == 0 {
		writeJSONError(w, http.StatusNotFound, "judge not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
