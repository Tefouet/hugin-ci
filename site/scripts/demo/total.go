package invoice

// Total returns the sum of the line amounts, in cents.
func Total(lines []int) int {
	sum := 0
	for _, l := range lines {
		sum += l
	}
	return sum
}
