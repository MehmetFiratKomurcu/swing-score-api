package handlers

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestValidatePrelimHeatSlotReorder(t *testing.T) {
	id1, id2, id3 := uuid.New(), uuid.New(), uuid.New()
	h1, h2 := uuid.New(), uuid.New()
	dbIDs := map[uuid.UUID]struct{}{id1: {}, id2: {}, id3: {}}
	heats := map[uuid.UUID]struct{}{h1: {}, h2: {}}

	t.Run("ok_swap_heats", func(t *testing.T) {
		slots := []putHeatSlotsEntry{
			{ID: id1, HeatID: h2, SlotOrder: 1},
			{ID: id2, HeatID: h2, SlotOrder: 2},
			{ID: id3, HeatID: h1, SlotOrder: 1},
		}
		st, msg := validatePrelimHeatSlotReorder(slots, dbIDs, heats)
		if st != 0 || msg != "" {
			t.Fatalf("want ok, got %d %q", st, msg)
		}
	})

	t.Run("wrong_count", func(t *testing.T) {
		slots := []putHeatSlotsEntry{
			{ID: id1, HeatID: h1, SlotOrder: 1},
			{ID: id2, HeatID: h1, SlotOrder: 2},
		}
		st, msg := validatePrelimHeatSlotReorder(slots, dbIDs, heats)
		if st != http.StatusBadRequest || msg == "" {
			t.Fatalf("want bad request, got %d %q", st, msg)
		}
	})

	t.Run("unknown_slot_id", func(t *testing.T) {
		unknown := uuid.New()
		slots := []putHeatSlotsEntry{
			{ID: id1, HeatID: h1, SlotOrder: 1},
			{ID: id2, HeatID: h1, SlotOrder: 2},
			{ID: unknown, HeatID: h1, SlotOrder: 3},
		}
		st, msg := validatePrelimHeatSlotReorder(slots, dbIDs, heats)
		if st != http.StatusBadRequest || msg != "unknown heat_slot id" {
			t.Fatalf("got %d %q", st, msg)
		}
	})

	t.Run("duplicate_slot_id", func(t *testing.T) {
		slots := []putHeatSlotsEntry{
			{ID: id1, HeatID: h1, SlotOrder: 1},
			{ID: id1, HeatID: h2, SlotOrder: 1},
			{ID: id2, HeatID: h1, SlotOrder: 2},
		}
		st, msg := validatePrelimHeatSlotReorder(slots, dbIDs, heats)
		if st != http.StatusBadRequest || msg != "duplicate heat_slot id" {
			t.Fatalf("got %d %q", st, msg)
		}
	})

	t.Run("invalid_heat_id", func(t *testing.T) {
		hBad := uuid.New()
		slots := []putHeatSlotsEntry{
			{ID: id1, HeatID: h1, SlotOrder: 1},
			{ID: id2, HeatID: h2, SlotOrder: 1},
			{ID: id3, HeatID: hBad, SlotOrder: 1},
		}
		st, msg := validatePrelimHeatSlotReorder(slots, dbIDs, heats)
		if st != http.StatusBadRequest || msg != "invalid heat_id" {
			t.Fatalf("got %d %q", st, msg)
		}
	})

	t.Run("non_consecutive_slot_order", func(t *testing.T) {
		slots := []putHeatSlotsEntry{
			{ID: id1, HeatID: h1, SlotOrder: 1},
			{ID: id2, HeatID: h1, SlotOrder: 3},
			{ID: id3, HeatID: h2, SlotOrder: 1},
		}
		st, msg := validatePrelimHeatSlotReorder(slots, dbIDs, heats)
		if st != http.StatusBadRequest || msg != "slot_order must be consecutive 1..n within each heat" {
			t.Fatalf("got %d %q", st, msg)
		}
	})
}
