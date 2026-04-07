package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/swingscore/swing-score-api/internal/models"
	"gorm.io/gorm"
)

type JudgesHandler struct {
	DB *gorm.DB
}

type judgeWithAssigned struct {
	models.Judge
	AssignedRounds  []string `json:"assigned_rounds"`   // "prelim", "final"
	VotesForPrelim  string   `json:"votes_for_prelim,omitempty"`
	VotesForFinal   string   `json:"votes_for_final,omitempty"`
}

func (h *JudgesHandler) ListForCompetition(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	var assignments []models.CompetitionJudge
	if err := h.DB.Where("competition_id = ?", compID).Find(&assignments).Error; err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to list assignments")
		return
	}
	roundsByJudge := make(map[uuid.UUID][]string)
	votesForPrelim := make(map[uuid.UUID]string)
	votesForFinal := make(map[uuid.UUID]string)
	for _, cj := range assignments {
		roundsByJudge[cj.JudgeID] = append(roundsByJudge[cj.JudgeID], cj.Round)
		vf := cj.VotesFor
		if vf == "" {
			vf = "lead"
		}
		if cj.Round == "prelim" {
			votesForPrelim[cj.JudgeID] = vf
		} else {
			votesForFinal[cj.JudgeID] = vf
		}
	}
	var judges []models.Judge
	if err := h.DB.Where("event_id = ?", comp.EventID).Order("name ASC").Find(&judges).Error; err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to list judges")
		return
	}
	if judges == nil {
		judges = []models.Judge{}
	}
	result := make([]judgeWithAssigned, len(judges))
	for i, j := range judges {
		rounds := roundsByJudge[j.ID]
		if rounds == nil {
			rounds = []string{}
		}
		result[i] = judgeWithAssigned{
			Judge:           j,
			AssignedRounds:  rounds,
			VotesForPrelim:  votesForPrelim[j.ID],
			VotesForFinal:   votesForFinal[j.ID],
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"judges": result})
}

func (h *JudgesHandler) Assign(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	var req struct {
		JudgeID  *uuid.UUID `json:"judge_id"`
		Round    *string    `json:"round"`     // "prelim" or "final", required
		VotesFor *string    `json:"votes_for"` // "lead" or "follow"
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.JudgeID == nil {
		writeJSONError(w, http.StatusBadRequest, "judge_id is required")
		return
	}
	if req.Round == nil || (*req.Round != "prelim" && *req.Round != "final") {
		writeJSONError(w, http.StatusBadRequest, "round is required and must be prelim or final")
		return
	}
	judgeID := *req.JudgeID
	round := *req.Round
	var judge models.Judge
	if err := h.DB.First(&judge, "id = ? AND event_id = ?", judgeID, comp.EventID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusNotFound, "judge not found or not in this event")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to get judge")
		return
	}
	votesFor := "lead"
	if req.VotesFor != nil && (*req.VotesFor == "lead" || *req.VotesFor == "follow") {
		votesFor = *req.VotesFor
	}
	var existing models.CompetitionJudge
	err := h.DB.Where("competition_id = ? AND judge_id = ? AND round = ?", compID, judgeID, round).First(&existing).Error
	if err == nil {
		writeJSONError(w, http.StatusConflict, "judge already assigned to this round")
		return
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		log.Printf("[judges] assign check existing failed: %v", err)
		writeJSONError(w, http.StatusInternalServerError, "failed to check assignment")
		return
	}
	cj := models.CompetitionJudge{CompetitionID: compID, JudgeID: judgeID, Round: round, VotesFor: votesFor}
	if err := h.DB.Create(&cj).Error; err != nil {
		log.Printf("[judges] assign create failed: %v", err)
		if isUniqueViolation(err) {
			writeJSONError(w, http.StatusConflict, "judge already assigned to this round")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to assign judge")
		return
	}
	writeJSON(w, http.StatusCreated, judge)
}

func (h *JudgesHandler) Unassign(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	judgeIDStr := chi.URLParam(r, "judgeId")
	judgeID, err := uuid.Parse(judgeIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid judge id")
		return
	}
	round := r.URL.Query().Get("round")
	if round != "prelim" && round != "final" {
		writeJSONError(w, http.StatusBadRequest, "round query param is required and must be prelim or final")
		return
	}
	res := h.DB.Where("competition_id = ? AND judge_id = ? AND round = ?", compID, judgeID, round).Delete(&models.CompetitionJudge{})
	if res.Error != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to unassign")
		return
	}
	if res.RowsAffected == 0 {
		writeJSONError(w, http.StatusNotFound, "assignment not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *JudgesHandler) Update(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	judgeIDStr := chi.URLParam(r, "judgeId")
	judgeID, err := uuid.Parse(judgeIDStr)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid judge id")
		return
	}
	var judge models.Judge
	if err := h.DB.First(&judge, "id = ? AND event_id = ?", judgeID, comp.EventID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusNotFound, "judge not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to get judge")
		return
	}
	var req struct {
		Name     *string `json:"name"`
		Email    *string `json:"email"`
		Round    *string `json:"round"`     // "prelim" or "final", required when updating votes_for
		VotesFor *string `json:"votes_for"` // "lead" or "follow"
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
	if err := h.DB.Model(&judge).Updates(map[string]interface{}{"name": judge.Name, "email": judge.Email}).Error; err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to update judge")
		return
	}
	if req.VotesFor != nil && (*req.VotesFor == "lead" || *req.VotesFor == "follow") {
		if req.Round == nil || (*req.Round != "prelim" && *req.Round != "final") {
			writeJSONError(w, http.StatusBadRequest, "round is required when updating votes_for and must be prelim or final")
			return
		}
		res := h.DB.Model(&models.CompetitionJudge{}).Where("competition_id = ? AND judge_id = ? AND round = ?", compID, judgeID, *req.Round).Update("votes_for", *req.VotesFor)
		if res.Error != nil {
			writeJSONError(w, http.StatusInternalServerError, "failed to update assignment")
			return
		}
		if res.RowsAffected == 0 {
			writeJSONError(w, http.StatusNotFound, "assignment not found for this round")
			return
		}
	}
	writeJSON(w, http.StatusOK, judge)
}
