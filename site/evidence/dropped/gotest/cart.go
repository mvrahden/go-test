package cart

// Total takes a tenth off orders above 100.
func Total(sum float64) float64 {
	if sum > 100 {
		return sum * 0.9
	}
	return sum
}
