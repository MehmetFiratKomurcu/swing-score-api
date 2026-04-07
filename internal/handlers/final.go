package handlers

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"sort"

	"github.com/google/uuid"
	"github.com/swingscore/swing-score-api/internal/models"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

type FinalHandler struct {
	DB *gorm.DB
}

func (h *FinalHandler) Get(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	var advanced []models.AdvancedToFinal
	h.DB.Where("competition_id = ?", compID).Find(&advanced)
	var pairs []models.Pair
	h.DB.Where("competition_id = ? AND round = ?", compID, "final").Order("created_at ASC").Find(&pairs)
	var prelimPairs []models.Pair
	h.DB.Where("competition_id = ? AND round = ?", compID, "prelim").Find(&prelimPairs)
	var heats []models.Heat
	h.DB.Where("competition_id = ? AND round = ?", compID, "final").Order("heat_number").Find(&heats)
	var slots []models.HeatSlot
	if len(heats) > 0 {
		var ids []uuid.UUID
		for _, he := range heats {
			ids = append(ids, he.ID)
		}
		h.DB.Where("heat_id IN ?", ids).Find(&slots)
	}
	var finalScores []models.FinalScore
	h.DB.Where("judge_id IN (SELECT judge_id FROM competition_judges WHERE competition_id = ? AND round = ?)", compID, "final").Find(&finalScores)

	var competitors []models.Competitor
	h.DB.Where("competition_id = ?", compID).Find(&competitors)
	compByID := make(map[uuid.UUID]models.Competitor)
	for _, c := range competitors {
		compByID[c.ID] = c
	}
	type finalistEntry struct {
		CompetitorID *uuid.UUID `json:"competitor_id,omitempty"`
		PairID       *uuid.UUID `json:"pair_id,omitempty"`
		Number       *int       `json:"number,omitempty"`
		Numbers      []int      `json:"numbers,omitempty"`
		DisplayName  string     `json:"display_name"`
	}
	var finalists []finalistEntry
	for _, a := range advanced {
		if a.CompetitorID != nil {
			c := compByID[*a.CompetitorID]
			finalists = append(finalists, finalistEntry{CompetitorID: a.CompetitorID, Number: c.Number, DisplayName: c.Name})
		} else if a.PairID != nil {
			for _, p := range prelimPairs {
				if p.ID == *a.PairID {
					lead, fol := compByID[p.LeadCompetitorID], compByID[p.FollowCompetitorID]
					nums := []int{}
					if lead.Number != nil {
						nums = append(nums, *lead.Number)
					}
					if fol.Number != nil {
						nums = append(nums, *fol.Number)
					}
					finalists = append(finalists, finalistEntry{PairID: a.PairID, Numbers: nums, DisplayName: lead.Name + " & " + fol.Name})
					break
				}
			}
		}
	}
	// Mix & match: finalists compete and are scored as final-round couples; list them in partnership order.
	if comp.DivisionType == "random_partner" && len(pairs) > 0 {
		advancedComp := make(map[uuid.UUID]struct{})
		for _, a := range advanced {
			if a.CompetitorID != nil {
				advancedComp[*a.CompetitorID] = struct{}{}
			}
		}
		finalists = nil
		var pairsFiltered []models.Pair
		for _, p := range pairs {
			if _, ok := advancedComp[p.LeadCompetitorID]; !ok {
				continue
			}
			if _, ok := advancedComp[p.FollowCompetitorID]; !ok {
				continue
			}
			pairsFiltered = append(pairsFiltered, p)
			lead, fol := compByID[p.LeadCompetitorID], compByID[p.FollowCompetitorID]
			nums := []int{}
			if lead.Number != nil {
				nums = append(nums, *lead.Number)
			}
			if fol.Number != nil {
				nums = append(nums, *fol.Number)
			}
			pid := p.ID
			finalists = append(finalists, finalistEntry{
				PairID:      &pid,
				Numbers:     nums,
				DisplayName: lead.Name + " & " + fol.Name,
			})
		}
		pairs = pairsFiltered
	}
	var judges []models.Judge
	var judgeIDs []uuid.UUID
	h.DB.Model(&models.CompetitionJudge{}).Where("competition_id = ? AND round = ?", compID, "final").Pluck("judge_id", &judgeIDs)
	if len(judgeIDs) > 0 {
		h.DB.Where("id IN ?", judgeIDs).Find(&judges)
	}
	if judges == nil {
		judges = []models.Judge{}
	}
	type leadFollow struct {
		CompetitorID uuid.UUID `json:"competitor_id"`
		Number       *int      `json:"number,omitempty"`
		Name         string   `json:"display_name"`
	}
	var finalistLeads, finalistFollows []leadFollow
	for _, a := range advanced {
		if a.CompetitorID != nil {
			c := compByID[*a.CompetitorID]
			if c.Role == "lead" {
				finalistLeads = append(finalistLeads, leadFollow{CompetitorID: c.ID, Number: c.Number, Name: c.Name})
			} else if c.Role == "follow" {
				finalistFollows = append(finalistFollows, leadFollow{CompetitorID: c.ID, Number: c.Number, Name: c.Name})
			}
			continue
		}
		if a.PairID != nil {
			for _, p := range prelimPairs {
				if p.ID == *a.PairID {
					lead, fol := compByID[p.LeadCompetitorID], compByID[p.FollowCompetitorID]
					finalistLeads = append(finalistLeads, leadFollow{CompetitorID: lead.ID, Number: lead.Number, Name: lead.Name})
					finalistFollows = append(finalistFollows, leadFollow{CompetitorID: fol.ID, Number: fol.Number, Name: fol.Name})
					break
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"advanced_to_final": advanced,
		"pairs":             pairs,
		"heats":             heats,
		"heat_slots":        slots,
		"final_scores":      finalScores,
		"finalists":         finalists,
		"judges":            judges,
		"finalist_leads":    finalistLeads,
		"finalist_follows":  finalistFollows,
	})
}

func (h *FinalHandler) PostPartnerships(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	if comp.DivisionType != "random_partner" {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "message": "no-op for non random_partner"})
		return
	}
	var req struct {
		Pairs []struct {
			LeadCompetitorID   uuid.UUID `json:"lead_competitor_id"`
			FollowCompetitorID uuid.UUID `json:"follow_competitor_id"`
		} `json:"pairs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	h.DB.Where("competition_id = ? AND round = ?", compID, "final").Delete(&models.Pair{})
	for _, p := range req.Pairs {
		pr := models.Pair{
			CompetitionID:      compID,
			LeadCompetitorID:   p.LeadCompetitorID,
			FollowCompetitorID: p.FollowCompetitorID,
			Round:              "final",
		}
		h.DB.Omit("ID").Create(&pr)
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *FinalHandler) PutScores(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	var req struct {
		Scores []struct {
			JudgeID      uuid.UUID  `json:"judge_id"`
			CompetitorID *uuid.UUID `json:"competitor_id"`
			PairID       *uuid.UUID `json:"pair_id"`
			Rank         int        `json:"rank"`
		} `json:"scores"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	finalJudgeIDs := getJudgeIDsForRound(h.DB, compID, "final")
	finalJudgeSet := make(map[uuid.UUID]bool)
	for _, id := range finalJudgeIDs {
		finalJudgeSet[id] = true
	}
	for _, s := range req.Scores {
		if !finalJudgeSet[s.JudgeID] {
			writeJSONError(w, http.StatusBadRequest, "all judge_id values must be assigned to final for this competition")
			return
		}
		if (s.CompetitorID == nil && s.PairID == nil) || (s.CompetitorID != nil && s.PairID != nil) {
			writeJSONError(w, http.StatusBadRequest, "each score must set exactly one of competitor_id or pair_id")
			return
		}
	}
	if err := h.DB.Transaction(func(tx *gorm.DB) error {
		res := tx.Exec(`
			DELETE FROM final_scores
			WHERE judge_id IN (SELECT judge_id FROM competition_judges WHERE competition_id = ? AND round = ?)
			AND (
				(competitor_id IS NOT NULL AND competitor_id IN (SELECT id FROM competitors WHERE competition_id = ?))
				OR (pair_id IS NOT NULL AND pair_id IN (SELECT id FROM pairs WHERE competition_id = ?))
			)
		`, compID, "final", compID, compID)
		if res.Error != nil {
			return res.Error
		}
		for _, s := range req.Scores {
			fs := models.FinalScore{JudgeID: s.JudgeID, Rank: s.Rank, CompetitorID: s.CompetitorID, PairID: s.PairID}
			if err := tx.Create(&fs).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to save scores")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *FinalHandler) GetResults(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	judgeCount := countJudgesForCompetition(h.DB, compID, "final")
	if judgeCount == 0 {
		writeJSON(w, http.StatusOK, map[string]interface{}{"results": []interface{}{}, "places": []interface{}{}})
		return
	}
	majority := (judgeCount / 2) + 1
	var scores []models.FinalScore
	// Only scores for this competition's finalists and final-round judges
	h.DB.Where(
		"judge_id IN (SELECT judge_id FROM competition_judges WHERE competition_id = ? AND round = ?) AND ((competitor_id IS NOT NULL AND competitor_id IN (SELECT id FROM competitors WHERE competition_id = ?)) OR (pair_id IS NOT NULL AND pair_id IN (SELECT id FROM pairs WHERE competition_id = ?)))",
		compID, "final", compID, compID,
	).Find(&scores)
	type entry struct {
		CompetitorID *uuid.UUID
		PairID       *uuid.UUID
		Ranks        []int
	}
	byEntity := make(map[string]*entry)
	for _, s := range scores {
		var key string
		if s.PairID != nil {
			key = "p:" + s.PairID.String()
		} else if s.CompetitorID != nil {
			key = "c:" + s.CompetitorID.String()
		} else {
			continue
		}
		if byEntity[key] == nil {
			byEntity[key] = &entry{CompetitorID: s.CompetitorID, PairID: s.PairID, Ranks: []int{}}
		}
		e := byEntity[key]
		if e != nil {
			e.Ranks = append(e.Ranks, s.Rank)
		}
	}
	var list []struct {
		Key   string   `json:"key"`
		Ranks []int    `json:"ranks"`
		Place int      `json:"place"`
	}
	for k, e := range byEntity {
		if e == nil {
			continue
		}
		ranks := e.Ranks
		if ranks == nil {
			ranks = []int{}
		}
		sort.Ints(ranks)
		list = append(list, struct {
			Key   string   `json:"key"`
			Ranks []int    `json:"ranks"`
			Place int      `json:"place"`
		}{Key: k, Ranks: ranks})
	}
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i].Ranks, list[j].Ranks
		for idx := 0; idx < len(a) && idx < len(b); idx++ {
			if idx >= majority {
				break
			}
			if a[idx] != b[idx] {
				return a[idx] < b[idx]
			}
		}
		return len(a) < len(b)
	})
	for i := range list {
		list[i].Place = i + 1
	}
	// Resolve display names: load competitors and prelim pairs for this competition
	var competitors []models.Competitor
	h.DB.Where("competition_id = ?", compID).Find(&competitors)
	compByID := make(map[uuid.UUID]models.Competitor)
	for _, c := range competitors {
		compByID[c.ID] = c
	}
	var pairsForNames []models.Pair
	h.DB.Where("competition_id = ? AND round IN ?", compID, []string{"prelim", "final"}).Find(&pairsForNames)
	pairByID := make(map[uuid.UUID]models.Pair)
	for _, p := range pairsForNames {
		pairByID[p.ID] = p
	}
	keyToName := make(map[string]string)
	for _, e := range byEntity {
		if e == nil {
			continue
		}
		if e.CompetitorID != nil {
			c := compByID[*e.CompetitorID]
			keyToName["c:"+e.CompetitorID.String()] = c.Name
		} else if e.PairID != nil {
			if p, ok := pairByID[*e.PairID]; ok {
				lead, fol := compByID[p.LeadCompetitorID], compByID[p.FollowCompetitorID]
				keyToName["p:"+e.PairID.String()] = lead.Name + " & " + fol.Name
			}
		}
	}
	type resultRow struct {
		Key         string `json:"key"`
		Ranks       []int  `json:"ranks"`
		Place       int    `json:"place"`
		DisplayName string `json:"display_name"`
	}
	var out []resultRow
	for _, row := range list {
		name := keyToName[row.Key]
		out = append(out, resultRow{Key: row.Key, Ranks: row.Ranks, Place: row.Place, DisplayName: name})
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"results": out, "places": out})
}

func (h *FinalHandler) Export(w http.ResponseWriter, r *http.Request) {
	format := r.URL.Query().Get("format")
	if format != "csv" && format != "xlsx" {
		format = "xlsx"
	}
	if _, ok := requireCompetitionForUser(w, r, h.DB); !ok {
		return
	}
	// Simple export: place, name(s)
	if format == "csv" {
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", "attachment; filename=final-results.csv")
		cw := csv.NewWriter(w)
		_ = cw.Write([]string{"Place", "Name"})
		cw.Flush()
		return
	}
	f := excelize.NewFile()
	sheet := "Sheet1"
	_ = f.SetCellValue(sheet, "A1", "Place")
	_ = f.SetCellValue(sheet, "B1", "Name")
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", "attachment; filename=final-results.xlsx")
	_ = f.Write(w)
}
