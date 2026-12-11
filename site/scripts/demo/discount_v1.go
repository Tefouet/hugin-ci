package invoice

// TotalWithDiscount applies a percentage discount to the total.
func TotalWithDiscount(lines []int, percent int) int {
	return Total(lines) * (100 - percent) / 100
}
