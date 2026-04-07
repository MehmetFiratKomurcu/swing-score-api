package scoring

import "sort"

// PrelimSlot holds YES and ALT counts for one slot (competitor or pair) in prelim.
type PrelimSlot struct {
	YesCount int
	AltCount int
}

// PrelimRank applies Relative Placement: sort by YES majority first, then YES-or-ALT majority, then by counts.
// Returns the permutation order (order[i] = original index of entry that should be at position i) and
// cutLineIndex (last 0-based index that made the cut; -1 if none).
func PrelimRank(slots []PrelimSlot, judgeCount int) (order []int, cutLineIndex int) {
	if judgeCount <= 0 || len(slots) == 0 {
		order = make([]int, len(slots))
		for i := range order {
			order[i] = i
		}
		return order, -1
	}
	majority := (judgeCount / 2) + 1
	order = make([]int, len(slots))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool {
		a, b := slots[order[i]], slots[order[j]]
		aYes := a.YesCount >= majority
		bYes := b.YesCount >= majority
		if aYes != bYes {
			return aYes // true before false
		}
		aAlt := (a.YesCount + a.AltCount) >= majority
		bAlt := (b.YesCount + b.AltCount) >= majority
		if aAlt != bAlt {
			return aAlt
		}
		if a.YesCount != b.YesCount {
			return a.YesCount > b.YesCount
		}
		return (a.YesCount + a.AltCount) > (b.YesCount + b.AltCount)
	})
	cutLineIndex = -1
	for i := range order {
		s := slots[order[i]]
		if s.YesCount >= majority || (s.YesCount+s.AltCount) >= majority {
			cutLineIndex = i
		}
	}
	return order, cutLineIndex
}
