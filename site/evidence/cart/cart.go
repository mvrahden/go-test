// Package cart totals a shopping cart.
package cart

var prices = map[string]float64{"apple": 1.50, "bread": 3.00}

// Total prices the items.
func Total(items ...string) float64 {
	var sum float64
	for _, item := range items {
		sum += prices[item]
	}
	return sum
}
