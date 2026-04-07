package scoring

import (
	"reflect"
	"testing"
)

func TestPrelimRank(t *testing.T) {
	t.Run("empty slots", func(t *testing.T) {
		order, cut := PrelimRank(nil, 5)
		if len(order) != 0 {
			t.Errorf("expected empty order, got len %d", len(order))
		}
		if cut != -1 {
			t.Errorf("expected cutLine -1, got %d", cut)
		}
		order, cut = PrelimRank([]PrelimSlot{}, 5)
		if len(order) != 0 {
			t.Errorf("expected empty order, got len %d", len(order))
		}
		if cut != -1 {
			t.Errorf("expected cutLine -1, got %d", cut)
		}
	})

	t.Run("single slot", func(t *testing.T) {
		slots := []PrelimSlot{{YesCount: 3, AltCount: 0}}
		order, cut := PrelimRank(slots, 5)
		if !reflect.DeepEqual(order, []int{0}) {
			t.Errorf("order want [0], got %v", order)
		}
		if cut != 0 {
			t.Errorf("cutLine want 0, got %d", cut)
		}
	})

	t.Run("relative placement order", func(t *testing.T) {
		// 3 judges, majority = 2. Slot A: 2 yes; B: 1 yes 1 alt; C: 0 yes 2 alt; D: 0 yes 0 alt.
		slots := []PrelimSlot{
			{YesCount: 0, AltCount: 0}, // D - no majority
			{YesCount: 2, AltCount: 0}, // A - yes majority
			{YesCount: 0, AltCount: 2}, // C - alt majority only
			{YesCount: 1, AltCount: 1}, // B - yes+alt majority
		}
		order, cut := PrelimRank(slots, 3)
		// Expected order: A(2y) first, then B(1y1a), then C(0y2a), then D(0y0a). So indices 1, 3, 2, 0.
		wantOrder := []int{1, 3, 2, 0}
		if !reflect.DeepEqual(order, wantOrder) {
			t.Errorf("order want %v, got %v", wantOrder, order)
		}
		// Cut: A, B, C make majority (yes or yes+alt); D does not. So cutLineIndex = 2.
		if cut != 2 {
			t.Errorf("cutLine want 2, got %d", cut)
		}
	})

	t.Run("tie break by yes then yes+alt", func(t *testing.T) {
		slots := []PrelimSlot{
			{YesCount: 2, AltCount: 1},
			{YesCount: 2, AltCount: 0},
			{YesCount: 2, AltCount: 2},
		}
		order, _ := PrelimRank(slots, 3)
		// All have yes majority. Sort by yes desc (all 2), then by yes+alt desc: 2+2=4, 2+1=3, 2+0=2. So indices 2, 0, 1.
		wantOrder := []int{2, 0, 1}
		if !reflect.DeepEqual(order, wantOrder) {
			t.Errorf("order want %v, got %v", wantOrder, order)
		}
	})
}
