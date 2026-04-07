package scoring

import (
	"testing"
)

func TestHeatSlotForIndex(t *testing.T) {
	tests := []struct {
		i        int
		nHeats   int
		heatWant int
		slotWant int
	}{
		{0, 3, 0, 1},
		{1, 3, 1, 1},
		{2, 3, 2, 1},
		{3, 3, 0, 2},
		{4, 3, 1, 2},
		{5, 3, 2, 2},
		{0, 1, 0, 1},
		{10, 1, 0, 11},
	}
	for _, tt := range tests {
		heat, slot := HeatSlotForIndex(tt.i, tt.nHeats)
		if heat != tt.heatWant || slot != tt.slotWant {
			t.Errorf("HeatSlotForIndex(%d, %d) = (%d, %d), want (%d, %d)",
				tt.i, tt.nHeats, heat, slot, tt.heatWant, tt.slotWant)
		}
	}
}

func TestHeatSlotForIndex_zeroHeats(t *testing.T) {
	heat, slot := HeatSlotForIndex(5, 0)
	if heat != 0 || slot != 1 {
		t.Errorf("HeatSlotForIndex(5, 0) = (%d, %d), want (0, 1)", heat, slot)
	}
}
