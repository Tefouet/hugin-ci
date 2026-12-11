package invoice

import "testing"

func TestTotal(t *testing.T) {
	if got := Total([]int{1250, 300}); got != 1550 {
		t.Fatalf("Total = %d, want 1550", got)
	}
}

func TestTotalWithDiscount(t *testing.T) {
	if got := TotalWithDiscount([]int{1000, 1000}, 10); got != 1800 {
		t.Fatalf("TotalWithDiscount = %d, want 1800", got)
	}
}
