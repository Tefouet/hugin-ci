package invoice

// TotalWithDiscount applies a percentage discount to the total, rounded to
// the nearest cent.
func TotalWithDiscount(lines []int, percent int) int {
	total := Total(lines)
	return total - (total*percent+50)/100
}
