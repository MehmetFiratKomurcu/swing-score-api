package handlers

import (
	"encoding/json"
	"net/http"
	"sort"

	"github.com/google/uuid"
	"github.com/swingscore/swing-score-api/internal/models"
	"github.com/swingscore/swing-score-api/internal/scoring"
	"gorm.io/gorm"
)

type prelimScoreEntry struct {
	HeatSlotID   uuid.UUID  `json:"heat_slot_id"`
	JudgeID      uuid.UUID  `json:"judge_id"`
	CompetitorID *uuid.UUID `json:"competitor_id,omitempty"` // for random_partner per-competitor vote
	IsYes        bool       `json:"is_yes"`
	AltRank      *int       `json:"alt_rank"`
}

func (h *PrelimHandler) PutScores(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	var req struct {
		Scores []prelimScoreEntry `json:"scores"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	var prelimJudgeIDs []uuid.UUID
	h.DB.Model(&models.CompetitionJudge{}).Where("competition_id = ? AND round = ?", compID, "prelim").Pluck("judge_id", &prelimJudgeIDs)
	prelimJudgeSet := make(map[uuid.UUID]bool)
	for _, id := range prelimJudgeIDs {
		prelimJudgeSet[id] = true
	}
	for _, e := range req.Scores {
		if !prelimJudgeSet[e.JudgeID] {
			writeJSONError(w, http.StatusBadRequest, "all judge_id values must be assigned to prelim for this competition")
			return
		}
	}
	if comp.DivisionType == "random_partner" && len(req.Scores) > 0 {
		var compJudges []models.CompetitionJudge
		h.DB.Where("competition_id = ? AND round = ?", compID, "prelim").Find(&compJudges)
		judgeVotesFor := make(map[uuid.UUID]string, len(compJudges))
		for _, cj := range compJudges {
			judgeVotesFor[cj.JudgeID] = cj.VotesFor
		}
		for _, e := range req.Scores {
			if e.CompetitorID == nil {
				writeJSONError(w, http.StatusBadRequest, errMixMatchCompetitorIDRequired.Error())
				return
			}
		}
		ids := collectCompetitorIDsFromPrelimScores(req.Scores)
		var competitors []models.Competitor
		if len(ids) > 0 {
			h.DB.Where("competition_id = ? AND id IN ?", compID, ids).Find(&competitors)
		}
		competitorByID := make(map[uuid.UUID]models.Competitor, len(competitors))
		for _, c := range competitors {
			competitorByID[c.ID] = c
		}
		for _, e := range req.Scores {
			c, ok := competitorByID[*e.CompetitorID]
			if !ok {
				writeJSONError(w, http.StatusBadRequest, errMixMatchCompetitorNotFound.Error())
				return
			}
			if err := validateRandomPartnerPrelimVote(c.Role, judgeVotesFor[e.JudgeID]); err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
		}
	}
	saveErr := h.DB.Transaction(func(tx *gorm.DB) error {
		var prelimSlots []models.HeatSlot
		if err := tx.Where("heat_id IN (SELECT id FROM heats WHERE competition_id = ? AND round = ?)", compID, "prelim").Find(&prelimSlots).Error; err != nil {
			return err
		}
		if len(prelimSlots) > 0 {
			if err := tx.Where("heat_slot_id IN ?", slotIDs(prelimSlots)).Delete(&models.PrelimScore{}).Error; err != nil {
				return err
			}
		}
		for _, e := range req.Scores {
			ps := models.PrelimScore{JudgeID: e.JudgeID, HeatSlotID: e.HeatSlotID, CompetitorID: e.CompetitorID, IsYes: e.IsYes, AltRank: e.AltRank}
			if err := tx.Create(&ps).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if saveErr != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to save scores")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

type prelimRankingRowJSON struct {
	SlotID       uuid.UUID `json:"slot_id"`
	CompetitorID uuid.UUID `json:"competitor_id"`
	PairID       uuid.UUID `json:"pair_id"`
	YesCount     int       `json:"yes_count"`
	AltCount     int       `json:"alt_count"`
}

func (h *PrelimHandler) GetResults(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	var slots []models.HeatSlot
	h.DB.Where("heat_id IN (SELECT id FROM heats WHERE competition_id = ? AND round = ?)", compID, "prelim").Find(&slots)
	if len(slots) == 0 {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"division_type":   comp.DivisionType,
			"ranking":         []interface{}{},
			"cut_line_index":  -1,
			"judge_count":     0,
			"lead_ranking":    []interface{}{},
			"follow_ranking":  []interface{}{},
			"lead_cut_line_index":   -1,
			"follow_cut_line_index": -1,
			"lead_judge_count":      0,
			"follow_judge_count":    0,
		})
		return
	}
	var scores []models.PrelimScore
	h.DB.Where("heat_slot_id IN ?", slotIDs(slots)).Find(&scores)

	if comp.DivisionType == "random_partner" {
		h.writeRandomPartnerPrelimResults(w, compID, comp.DivisionType, slots, scores)
		return
	}

	// Solo / fixed_partner: one row per heat slot (pair or competitor).
	type slotScore struct {
		SlotID       uuid.UUID  `json:"slot_id"`
		YesCount     int        `json:"yes_count"`
		AltCount     int        `json:"alt_count"`
		CompetitorID *uuid.UUID `json:"competitor_id,omitempty"`
		PairID       *uuid.UUID `json:"pair_id,omitempty"`
	}
	scoreBySlot := make(map[uuid.UUID]*slotScore)
	for _, s := range slots {
		scoreBySlot[s.ID] = &slotScore{SlotID: s.ID, CompetitorID: s.CompetitorID, PairID: s.PairID}
	}
	prelimJudgeIDs := getJudgeIDsForRound(h.DB, compID, "prelim")
	prelimJudgeSet := make(map[uuid.UUID]bool)
	for _, id := range prelimJudgeIDs {
		prelimJudgeSet[id] = true
	}
	for _, sc := range scores {
		if _, ok := scoreBySlot[sc.HeatSlotID]; !ok || !prelimJudgeSet[sc.JudgeID] {
			continue
		}
		if sc.IsYes {
			scoreBySlot[sc.HeatSlotID].YesCount++
		} else if sc.AltRank == nil || *sc.AltRank > 0 {
			scoreBySlot[sc.HeatSlotID].AltCount++
		}
	}
	var list []*slotScore
	for _, v := range scoreBySlot {
		list = append(list, v)
	}
	judgeCount := countJudgesForCompetition(h.DB, compID, "prelim")
	prelimSlots := make([]scoring.PrelimSlot, len(list))
	for i, s := range list {
		prelimSlots[i] = scoring.PrelimSlot{YesCount: s.YesCount, AltCount: s.AltCount}
	}
	order, cutLine := scoring.PrelimRank(prelimSlots, judgeCount)
	sorted := make([]*slotScore, len(list))
	for j, origIdx := range order {
		sorted[j] = list[origIdx]
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"division_type":  comp.DivisionType,
		"ranking":        sorted,
		"cut_line_index": cutLine,
		"judge_count":    judgeCount,
	})
}

func (h *PrelimHandler) writeRandomPartnerPrelimResults(w http.ResponseWriter, compID uuid.UUID, divisionType string, slots []models.HeatSlot, scores []models.PrelimScore) {
	var competitors []models.Competitor
	h.DB.Where("competition_id = ?", compID).Find(&competitors)
	compByID := make(map[uuid.UUID]models.Competitor, len(competitors))
	for _, c := range competitors {
		compByID[c.ID] = c
	}
	var prelimPairs []models.Pair
	h.DB.Where("competition_id = ? AND round = ?", compID, "prelim").Find(&prelimPairs)

	var compJudges []models.CompetitionJudge
	h.DB.Where("competition_id = ? AND round = ?", compID, "prelim").Find(&compJudges)
	judgeVotesFor := make(map[uuid.UUID]string, len(compJudges))
	prelimJudgeSet := make(map[uuid.UUID]bool, len(compJudges))
	for _, cj := range compJudges {
		prelimJudgeSet[cj.JudgeID] = true
		vf := cj.VotesFor
		if vf != "follow" {
			vf = "lead"
		}
		judgeVotesFor[cj.JudgeID] = vf
	}
	leadJudgeCount := countPrelimJudgesVotesFor(h.DB, compID, "lead")
	followJudgeCount := countPrelimJudgesVotesFor(h.DB, compID, "follow")

	type bucket struct {
		CompID   uuid.UUID
		PairID   uuid.UUID
		SlotID   uuid.UUID
		Yes, Alt int
	}
	pairToSlot := make(map[uuid.UUID]uuid.UUID)
	for _, s := range slots {
		if s.PairID != nil {
			pairToSlot[*s.PairID] = s.ID
		}
	}
	leadBuckets := make(map[uuid.UUID]*bucket)
	followBuckets := make(map[uuid.UUID]*bucket)
	for _, p := range prelimPairs {
		sid := pairToSlot[p.ID]
		leadBuckets[p.LeadCompetitorID] = &bucket{CompID: p.LeadCompetitorID, PairID: p.ID, SlotID: sid}
		followBuckets[p.FollowCompetitorID] = &bucket{CompID: p.FollowCompetitorID, PairID: p.ID, SlotID: sid}
	}

	for _, sc := range scores {
		if sc.CompetitorID == nil || !prelimJudgeSet[sc.JudgeID] {
			continue
		}
		c := compByID[*sc.CompetitorID]
		jvf := judgeVotesFor[sc.JudgeID]
		if c.Role == "lead" && jvf == "lead" {
			b := leadBuckets[*sc.CompetitorID]
			if b == nil {
				continue
			}
			if sc.IsYes {
				b.Yes++
			} else if sc.AltRank == nil || *sc.AltRank > 0 {
				b.Alt++
			}
		}
		if c.Role == "follow" && jvf == "follow" {
			b := followBuckets[*sc.CompetitorID]
			if b == nil {
				continue
			}
			if sc.IsYes {
				b.Yes++
			} else if sc.AltRank == nil || *sc.AltRank > 0 {
				b.Alt++
			}
		}
	}

	toSortedJSON := func(buckets map[uuid.UUID]*bucket, judgeCount int) ([]prelimRankingRowJSON, int) {
		list := make([]*bucket, 0, len(buckets))
		for _, b := range buckets {
			list = append(list, b)
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].PairID != list[j].PairID {
				return list[i].PairID.String() < list[j].PairID.String()
			}
			return list[i].CompID.String() < list[j].CompID.String()
		})
		prelimSlots := make([]scoring.PrelimSlot, len(list))
		for i, b := range list {
			prelimSlots[i] = scoring.PrelimSlot{YesCount: b.Yes, AltCount: b.Alt}
		}
		order, cutLine := scoring.PrelimRank(prelimSlots, judgeCount)
		out := make([]prelimRankingRowJSON, len(list))
		for j, origIdx := range order {
			b := list[origIdx]
			out[j] = prelimRankingRowJSON{
				SlotID:       b.SlotID,
				CompetitorID: b.CompID,
				PairID:       b.PairID,
				YesCount:     b.Yes,
				AltCount:     b.Alt,
			}
		}
		return out, cutLine
	}

	leadRanking, leadCut := toSortedJSON(leadBuckets, leadJudgeCount)
	followRanking, followCut := toSortedJSON(followBuckets, followJudgeCount)
	totalJudges := leadJudgeCount + followJudgeCount

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"division_type":           divisionType,
		"ranking":                 []interface{}{},
		"cut_line_index":          -1,
		"judge_count":             totalJudges,
		"lead_ranking":            leadRanking,
		"lead_cut_line_index":     leadCut,
		"lead_judge_count":        leadJudgeCount,
		"follow_ranking":          followRanking,
		"follow_cut_line_index":   followCut,
		"follow_judge_count":      followJudgeCount,
	})
}

func slotIDs(slots []models.HeatSlot) []uuid.UUID {
	ids := make([]uuid.UUID, len(slots))
	for i, s := range slots {
		ids[i] = s.ID
	}
	return ids
}

func getJudgeIDsForRound(db *gorm.DB, compID uuid.UUID, round string) []uuid.UUID {
	var ids []uuid.UUID
	db.Model(&models.CompetitionJudge{}).Where("competition_id = ? AND round = ?", compID, round).Pluck("judge_id", &ids)
	return ids
}

func countJudgesForCompetition(db *gorm.DB, compID uuid.UUID, round string) int {
	var n int64
	db.Model(&models.CompetitionJudge{}).Where("competition_id = ? AND round = ?", compID, round).Count(&n)
	return int(n)
}

func countPrelimJudgesVotesFor(db *gorm.DB, compID uuid.UUID, votesFor string) int {
	var n int64
	db.Model(&models.CompetitionJudge{}).Where("competition_id = ? AND round = ? AND votes_for = ?", compID, "prelim", votesFor).Count(&n)
	return int(n)
}

func (h *PrelimHandler) Advance(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	var req struct {
		CompetitorIDs []uuid.UUID `json:"competitor_ids"`
		PairIDs       []uuid.UUID `json:"pair_ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	// Drop final-round pair rows so a new advance does not leave stale couples (random_partner print/finalists used all final pairs).
	h.DB.Where("competition_id = ? AND round = ?", compID, "final").Delete(&models.Pair{})
	h.DB.Where("competition_id = ?", compID).Delete(&models.AdvancedToFinal{})
	for _, id := range req.CompetitorIDs {
		h.DB.Create(&models.AdvancedToFinal{CompetitionID: compID, CompetitorID: &id})
	}
	for _, id := range req.PairIDs {
		h.DB.Create(&models.AdvancedToFinal{CompetitionID: compID, PairID: &id})
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
