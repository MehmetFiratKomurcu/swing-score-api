package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/swingscore/swing-score-api/internal/models"
	"gorm.io/gorm"
)

type CompetitorsHandler struct {
	DB *gorm.DB
}

var competitorRoles = map[string]bool{"lead": true, "follow": true, "solo": true}

func (h *CompetitorsHandler) List(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	var list []models.Competitor
	if err := h.DB.Where("competition_id = ?", compID).Order("number ASC NULLS LAST, name ASC").Find(&list).Error; err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to list competitors")
		return
	}
	if list == nil {
		list = []models.Competitor{}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"competitors": list})
}

type createCompetitorRequest struct {
	Name        string `json:"name"`
	Role        string `json:"role"`
	Email       string `json:"email"`
	Number      *int   `json:"number"`
	PartnerName string `json:"partner_name"`
}

func (h *CompetitorsHandler) Create(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	var req createCompetitorRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.Name == "" {
		writeJSONError(w, http.StatusBadRequest, "name is required")
		return
	}
	if !competitorRoles[req.Role] {
		writeJSONError(w, http.StatusBadRequest, "role must be lead, follow, or solo")
		return
	}
	number := req.Number
	if comp.NumberAssignmentMode == "auto" && number == nil {
		var maxNum *int
		h.DB.Model(&models.Competitor{}).Where("competition_id = ?", compID).Select("MAX(number)").Scan(&maxNum)
		next := 1
		if maxNum != nil {
			next = *maxNum + 1
		}
		number = &next
	}
	if number != nil {
		var exists int64
		h.DB.Model(&models.Competitor{}).Where("competition_id = ? AND number = ?", compID, *number).Count(&exists)
		if exists > 0 {
			writeJSONError(w, http.StatusConflict, "competitor number already in use")
			return
		}
	}
	c := models.Competitor{
		CompetitionID: compID,
		Name:          req.Name,
		Role:          req.Role,
		Email:         req.Email,
		Number:        number,
		PartnerName:   req.PartnerName,
	}
	if err := h.DB.Omit("ID").Create(&c).Error; err != nil {
		if isUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "competitor number already in use")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to create competitor")
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

type patchCompetitorRequest struct {
	Name        *string `json:"name"`
	Role        *string `json:"role"`
	Email       *string `json:"email"`
	Number      *int    `json:"number"`
	PartnerName *string `json:"partner_name"`
}

func (h *CompetitorsHandler) Update(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid competitor id")
		return
	}
	var c models.Competitor
	if err := h.DB.First(&c, "id = ? AND competition_id = ?", id, compID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusNotFound, "competitor not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to get competitor")
		return
	}
	var req patchCompetitorRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	updates := make(map[string]interface{})
	if req.Name != nil {
		updates["name"] = *req.Name
	}
	if req.Role != nil {
		if !competitorRoles[*req.Role] {
			writeJSONError(w, http.StatusBadRequest, "role must be lead, follow, or solo")
			return
		}
		updates["role"] = *req.Role
	}
	if req.Email != nil {
		updates["email"] = *req.Email
	}
	if req.Number != nil {
		var exists int64
		h.DB.Model(&models.Competitor{}).Where("competition_id = ? AND number = ? AND id != ?", compID, *req.Number, id).Count(&exists)
		if exists > 0 {
			writeJSONError(w, http.StatusConflict, "competitor number already in use")
			return
		}
		updates["number"] = *req.Number
	}
	if req.PartnerName != nil {
		updates["partner_name"] = *req.PartnerName
	}
	if len(updates) == 0 {
		writeJSON(w, http.StatusOK, c)
		return
	}
	if err := h.DB.Model(&c).Updates(updates).Error; err != nil {
		if isUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "competitor number already in use")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to update competitor")
		return
	}
	h.DB.First(&c, "id = ?", id)
	writeJSON(w, http.StatusOK, c)
}

func (h *CompetitorsHandler) Delete(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	idStr := chi.URLParam(r, "id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid competitor id")
		return
	}
	res := h.DB.Where("id = ? AND competition_id = ?", id, compID).Delete(&models.Competitor{})
	if res.Error != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to delete competitor")
		return
	}
	if res.RowsAffected == 0 {
		writeJSONError(w, http.StatusNotFound, "competitor not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
