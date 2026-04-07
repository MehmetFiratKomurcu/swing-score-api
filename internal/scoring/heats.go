package scoring

// HeatSlotForIndex returns the heat index (0-based) and slot order (1-based) for the i-th item
// when distributing nItems across nHeats in round-robin (item i goes to heat i%nHeats, slot i/nHeats+1).
func HeatSlotForIndex(i, nHeats int) (heatIndex int, slotOrder int) {
	if nHeats <= 0 {
		return 0, 1
	}
	return i % nHeats, (i / nHeats) + 1
}
