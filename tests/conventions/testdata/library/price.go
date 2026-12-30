// Package price is the getting started guide's library example. The guide
// shows a test that passes under plain go test.
package price

// Total sums the item prices.
func Total(items []int) int {
	sum := 0
	for _, n := range items {
		sum += n
	}
	return sum
}
