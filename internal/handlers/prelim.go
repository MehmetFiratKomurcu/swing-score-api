package handlers

import (
	"encoding/json"
	"math/rand"
	"net/http"

	"github.com/google/uuid"
	"github.com/swingscore/swing-score-api/internal/models"
	"gorm.io/gorm"
)

type PrelimHandler struct {
	DB *gorm.DB
}

func (h *PrelimHandler) Get(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	var config models.PrelimConfig
	hasConfig := h.DB.First(&config, "competition_id = ?", compID).Error == nil
	var heats []models.Heat
	h.DB.Where("competition_id = ? AND round = ?", compID, "prelim").Order("heat_number").Find(&heats)
	var slots []models.HeatSlot
	if len(heats) > 0 {
		var ids []uuid.UUID
		for _, he := range heats {
			ids = append(ids, he.ID)
		}
		h.DB.Where("heat_id IN ?", ids).Order("heat_id, slot_order").Find(&slots)
	}
	// Enrich slots with number(s) and display_name for scoring UI
	type slotDisplay struct {
		ID           uuid.UUID   `json:"id"`
		HeatID       uuid.UUID   `json:"heat_id"`
		SlotOrder    int         `json:"slot_order"`
		CompetitorID *uuid.UUID  `json:"competitor_id,omitempty"`
		PairID       *uuid.UUID  `json:"pair_id,omitempty"`
		Numbers      []int       `json:"numbers"`
		DisplayName  string      `json:"display_name"`
		ScoringRole  string      `json:"scoring_role,omitempty"` // "lead" | "follow" for random_partner (one row per dancer)
	}
	var competitors []models.Competitor
	h.DB.Where("competition_id = ?", compID).Find(&competitors)
	compByID := make(map[uuid.UUID]models.Competitor)
	for _, c := range competitors {
		compByID[c.ID] = c
	}
	var pairs []models.Pair
	h.DB.Where("competition_id = ? AND round = ?", compID, "prelim").Find(&pairs)
	pairByID := make(map[uuid.UUID]models.Pair)
	for _, p := range pairs {
		pairByID[p.ID] = p
	}
	slotsWithDisplay := make([]slotDisplay, 0, len(slots)*2)
	for _, s := range slots {
		if s.CompetitorID != nil {
			sd := slotDisplay{ID: s.ID, HeatID: s.HeatID, SlotOrder: s.SlotOrder, CompetitorID: s.CompetitorID, PairID: s.PairID}
			if c, ok := compByID[*s.CompetitorID]; ok {
				if c.Number != nil {
					sd.Numbers = []int{*c.Number}
				}
				sd.DisplayName = c.Name
				if comp.DivisionType == "random_partner" {
					if c.Role == "lead" {
						sd.ScoringRole = "lead"
					} else if c.Role == "follow" {
						sd.ScoringRole = "follow"
					}
				}
			}
			slotsWithDisplay = append(slotsWithDisplay, sd)
		} else if s.PairID != nil {
			if p, ok := pairByID[*s.PairID]; ok {
				lead := compByID[p.LeadCompetitorID]
				follow := compByID[p.FollowCompetitorID]
				if comp.DivisionType == "random_partner" {
					// Mix and match: one row per competitor (yes/maybe per competitor, not per pair)
					sdLead := slotDisplay{ID: s.ID, HeatID: s.HeatID, SlotOrder: s.SlotOrder, PairID: &p.ID}
					sdLead.CompetitorID = &p.LeadCompetitorID
					if lead.Number != nil {
						sdLead.Numbers = []int{*lead.Number}
					}
					sdLead.DisplayName = lead.Name
					sdLead.ScoringRole = "lead"
					slotsWithDisplay = append(slotsWithDisplay, sdLead)
					sdFollow := slotDisplay{ID: s.ID, HeatID: s.HeatID, SlotOrder: s.SlotOrder, PairID: &p.ID}
					sdFollow.CompetitorID = &p.FollowCompetitorID
					if follow.Number != nil {
						sdFollow.Numbers = []int{*follow.Number}
					}
					sdFollow.DisplayName = follow.Name
					sdFollow.ScoringRole = "follow"
					slotsWithDisplay = append(slotsWithDisplay, sdFollow)
				} else {
					sd := slotDisplay{ID: s.ID, HeatID: s.HeatID, SlotOrder: s.SlotOrder, CompetitorID: s.CompetitorID, PairID: s.PairID}
					if lead.Number != nil {
						sd.Numbers = append(sd.Numbers, *lead.Number)
					}
					if follow.Number != nil {
						sd.Numbers = append(sd.Numbers, *follow.Number)
					}
					sd.DisplayName = lead.Name + " & " + follow.Name
					slotsWithDisplay = append(slotsWithDisplay, sd)
				}
			}
		}
	}
	var compJudges []models.CompetitionJudge
	h.DB.Where("competition_id = ? AND round = ?", compID, "prelim").Find(&compJudges)
	var judgeIDs []uuid.UUID
	for _, cj := range compJudges {
		judgeIDs = append(judgeIDs, cj.JudgeID)
	}
	var judges []models.Judge
	if len(judgeIDs) > 0 {
		h.DB.Where("id IN ?", judgeIDs).Find(&judges)
	}
	if judges == nil {
		judges = []models.Judge{}
	}
	judgeByID := make(map[uuid.UUID]models.Judge, len(judges))
	for _, j := range judges {
		judgeByID[j.ID] = j
	}
	type judgeWithPrelimVotes struct {
		models.Judge
		VotesForPrelim string `json:"votes_for_prelim"`
	}
	judgesOut := make([]judgeWithPrelimVotes, 0, len(compJudges))
	for _, cj := range compJudges {
		j, ok := judgeByID[cj.JudgeID]
		if !ok {
			continue
		}
		vf := cj.VotesFor
		if vf != "follow" {
			vf = "lead"
		}
		judgesOut = append(judgesOut, judgeWithPrelimVotes{Judge: j, VotesForPrelim: vf})
	}
	prelimScores := []models.PrelimScore{}
	if len(slots) > 0 {
		ids := slotIDs(slots)
		h.DB.Where("heat_slot_id IN ?", ids).Find(&prelimScores)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"config":      config,
		"has_config":  hasConfig,
		"heats":       heats,
		"heat_slots":  slotsWithDisplay,
		"judges":      judgesOut,
		"scores":      prelimScores,
	})
}

type putPrelimConfigRequest struct {
	HeatCount         int  `json:"heat_count"`
	YesCount          int  `json:"yes_count"`
	AlternateCount    int  `json:"alternate_count"`
	AlternatesRanked  bool `json:"alternates_ranked"`
}

func (h *PrelimHandler) PutConfig(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	var req putPrelimConfigRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if req.HeatCount < 1 || req.YesCount < 0 || req.AlternateCount < 0 {
		writeJSONError(w, http.StatusBadRequest, "heat_count >= 1, yes_count and alternate_count >= 0")
		return
	}
	cfg := models.PrelimConfig{
		CompetitionID:    compID,
		HeatCount:        req.HeatCount,
		YesCount:         req.YesCount,
		AlternateCount:   req.AlternateCount,
		AlternatesRanked: req.AlternatesRanked,
	}
	if err := h.DB.Save(&cfg).Error; err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to save config")
		return
	}
	// Re-read so response matches DB (and timestamps are correct).
	if err := h.DB.First(&cfg, "competition_id = ?", compID).Error; err != nil {
		writeJSONError(w, http.StatusInternalServerError, "failed to load config")
		return
	}
	writeJSON(w, http.StatusOK, cfg)
}

func (h *PrelimHandler) GenerateHeats(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	var cfg models.PrelimConfig
	if err := h.DB.First(&cfg, "competition_id = ?", compID).Error; err != nil {
		writeJSONError(w, http.StatusBadRequest, "prelim config not set")
		return
	}
	// Delete existing prelim heats/slots/pairs for this competition
	h.DB.Where("heat_id IN (SELECT id FROM heats WHERE competition_id = ? AND round = ?)", compID, "prelim").Delete(&models.HeatSlot{})
	h.DB.Where("competition_id = ? AND round = ?", compID, "prelim").Delete(&models.Heat{})
	h.DB.Where("competition_id = ? AND round = ?", compID, "prelim").Delete(&models.Pair{})

	var competitors []models.Competitor
	h.DB.Where("competition_id = ?", compID).Order("number ASC NULLS LAST, name").Find(&competitors)
	if len(competitors) == 0 {
		writeJSONError(w, http.StatusBadRequest, "no competitors")
		return
	}

	createHeats := func() []models.Heat {
		var heats []models.Heat
		for n := 1; n <= cfg.HeatCount; n++ {
			heat := models.Heat{CompetitionID: compID, Round: "prelim", HeatNumber: n}
			h.DB.Omit("ID").Create(&heat)
			heats = append(heats, heat)
		}
		return heats
	}

	switch comp.DivisionType {
	case "solo":
		heats := createHeats()
		for i, c := range competitors {
			heat := heats[i%cfg.HeatCount]
			slotOrder := i/cfg.HeatCount + 1
			slot := models.HeatSlot{HeatID: heat.ID, SlotOrder: slotOrder, CompetitorID: &c.ID}
			h.DB.Omit("ID").Create(&slot)
		}
	case "random_partner":
		var leads, follows []models.Competitor
		for _, c := range competitors {
			if c.Role == "lead" {
				leads = append(leads, c)
			} else if c.Role == "follow" {
				follows = append(follows, c)
			}
		}
		n := len(leads)
		if len(follows) < n {
			n = len(follows)
		}
		if n == 0 {
			writeJSONError(w, http.StatusBadRequest, "need at least one lead and one follow")
			return
		}
		rand.Shuffle(len(leads), func(i, j int) { leads[i], leads[j] = leads[j], leads[i] })
		rand.Shuffle(len(follows), func(i, j int) { follows[i], follows[j] = follows[j], follows[i] })
		var pairs []models.Pair
		for i := 0; i < n; i++ {
			p := models.Pair{
				CompetitionID:      compID,
				LeadCompetitorID:   leads[i].ID,
				FollowCompetitorID: follows[i].ID,
				Round:              "prelim",
			}
			h.DB.Omit("ID").Create(&p)
			pairs = append(pairs, p)
		}
		heats := createHeats()
		for i, p := range pairs {
			heat := heats[i%cfg.HeatCount]
			slotOrderPair := i / cfg.HeatCount
			orderLead := 2*slotOrderPair + 1
			orderFollow := 2*slotOrderPair + 2
			leadID := p.LeadCompetitorID
			followID := p.FollowCompetitorID
			slotLead := models.HeatSlot{HeatID: heat.ID, SlotOrder: orderLead, CompetitorID: &leadID}
			slotFollow := models.HeatSlot{HeatID: heat.ID, SlotOrder: orderFollow, CompetitorID: &followID}
			h.DB.Omit("ID").Create(&slotLead)
			h.DB.Omit("ID").Create(&slotFollow)
		}
	case "fixed_partner":
		partnerToPair := make(map[string][]models.Competitor)
		for _, c := range competitors {
			key := c.PartnerName
			if key == "" {
				key = c.Name
			}
			partnerToPair[key] = append(partnerToPair[key], c)
		}
		var pairs []models.Pair
		for _, group := range partnerToPair {
			var lead, follow *models.Competitor
			for i := range group {
				if group[i].Role == "lead" {
					lead = &group[i]
				} else if group[i].Role == "follow" {
					follow = &group[i]
				}
			}
			if lead != nil && follow != nil {
				p := models.Pair{
					CompetitionID:      compID,
					LeadCompetitorID:   lead.ID,
					FollowCompetitorID: follow.ID,
					Round:              "prelim",
				}
				h.DB.Omit("ID").Create(&p)
				pairs = append(pairs, p)
			}
		}
		heats := createHeats()
		for i, p := range pairs {
			heat := heats[i%cfg.HeatCount]
			slotOrder := i/cfg.HeatCount + 1
			slot := models.HeatSlot{HeatID: heat.ID, SlotOrder: slotOrder, PairID: &p.ID}
			h.DB.Omit("ID").Create(&slot)
		}
	default:
		writeJSONError(w, http.StatusBadRequest, "unknown division type")
		return
	}

	var heats []models.Heat
	h.DB.Where("competition_id = ? AND round = ?", compID, "prelim").Order("heat_number").Find(&heats)
	var slots []models.HeatSlot
	if len(heats) > 0 {
		var ids []uuid.UUID
		for _, he := range heats {
			ids = append(ids, he.ID)
		}
		h.DB.Where("heat_id IN ?", ids).Order("heat_id, slot_order").Find(&slots)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"heats": heats, "heat_slots": slots})
}

func (h *PrelimHandler) ReRandomize(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	if comp.DivisionType != "random_partner" {
		writeJSONError(w, http.StatusBadRequest, "re-randomize only for random_partner")
		return
	}
	h.GenerateHeats(w, r)
}
