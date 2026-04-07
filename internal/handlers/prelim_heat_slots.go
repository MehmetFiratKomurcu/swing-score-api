package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"sort"

	"github.com/google/uuid"
	"github.com/swingscore/swing-score-api/internal/models"
	"gorm.io/gorm"
)

type putHeatSlotsEntry struct {
	ID        uuid.UUID `json:"id"`
	HeatID    uuid.UUID `json:"heat_id"`
	SlotOrder int       `json:"slot_order"`
}

// validatePrelimHeatSlotReorder checks payload against known prelim slot and heat IDs.
// Returns (0, "") if ok, else HTTP status and error message.
func validatePrelimHeatSlotReorder(slots []putHeatSlotsEntry, dbSlotIDs map[uuid.UUID]struct{}, prelimHeatIDs map[uuid.UUID]struct{}) (int, string) {
	if len(slots) != len(dbSlotIDs) {
		return http.StatusBadRequest, "slots must include every prelim heat_slot exactly once"
	}
	seen := make(map[uuid.UUID]bool, len(slots))
	for _, s := range slots {
		if _, ok := dbSlotIDs[s.ID]; !ok {
			return http.StatusBadRequest, "unknown heat_slot id"
		}
		if seen[s.ID] {
			return http.StatusBadRequest, "duplicate heat_slot id"
		}
		seen[s.ID] = true
		if _, ok := prelimHeatIDs[s.HeatID]; !ok {
			return http.StatusBadRequest, "invalid heat_id"
		}
	}
	byHeat := make(map[uuid.UUID][]putHeatSlotsEntry)
	for _, s := range slots {
		byHeat[s.HeatID] = append(byHeat[s.HeatID], s)
	}
	for _, list := range byHeat {
		sort.Slice(list, func(i, j int) bool { return list[i].SlotOrder < list[j].SlotOrder })
		for i := range list {
			if list[i].SlotOrder != i+1 {
				return http.StatusBadRequest, "slot_order must be consecutive 1..n within each heat"
			}
		}
	}
	return 0, ""
}

func (h *PrelimHandler) PutHeatSlots(w http.ResponseWriter, r *http.Request) {
	comp, ok := requireCompetitionForUser(w, r, h.DB)
	if !ok {
		return
	}
	compID := comp.ID
	var req struct {
		Slots []putHeatSlotsEntry `json:"slots"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	var heats []models.Heat
	h.DB.Where("competition_id = ? AND round = ?", compID, "prelim").Find(&heats)
	prelimHeatIDs := make(map[uuid.UUID]struct{}, len(heats))
	var heatIDs []uuid.UUID
	for _, he := range heats {
		prelimHeatIDs[he.ID] = struct{}{}
		heatIDs = append(heatIDs, he.ID)
	}

	var dbSlots []models.HeatSlot
	if len(heatIDs) > 0 {
		h.DB.Where("heat_id IN ?", heatIDs).Find(&dbSlots)
	}

	dbSlotIDs := make(map[uuid.UUID]struct{}, len(dbSlots))
	for _, s := range dbSlots {
		dbSlotIDs[s.ID] = struct{}{}
	}

	if len(req.Slots) != len(dbSlotIDs) {
		writeJSONError(w, http.StatusBadRequest, "slots must include every prelim heat_slot exactly once")
		return
	}

	if st, msg := validatePrelimHeatSlotReorder(req.Slots, dbSlotIDs, prelimHeatIDs); st != 0 {
		writeJSONError(w, st, msg)
		return
	}

	err := h.DB.Transaction(func(tx *gorm.DB) error {
		for _, s := range req.Slots {
			res := tx.Model(&models.HeatSlot{}).Where("id = ?", s.ID).Updates(map[string]interface{}{
				"heat_id":    s.HeatID,
				"slot_order": s.SlotOrder,
			})
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected != 1 {
				return gorm.ErrRecordNotFound
			}
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			writeJSONError(w, http.StatusConflict, "failed to update heat_slot")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, "failed to update heat slots")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
