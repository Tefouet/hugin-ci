package invoice

import "testing"

func TestShipping(t *testing.T) {
	cases := []struct {
		country string
		grams   int
		express bool
		want    int
	}{
		{"FR", 500, false, 490}, {"BE", 500, false, 690}, {"DE", 500, false, 790},
		{"CA", 500, false, 1890}, {"US", 500, false, 2490}, {"FR", 2000, false, 690},
		{"FR", 6000, false, 1290}, {"FR", 30000, true, 5000}, {"CA", 500, true, 2790},
		{"LU", 500, false, 690}, {"NL", 500, false, 790},
	}
	for _, c := range cases {
		if got := Shipping(c.country, c.grams, c.express); got != c.want {
			t.Errorf("Shipping(%q, %d, %v) = %d, want %d", c.country, c.grams, c.express, got, c.want)
		}
	}
}
