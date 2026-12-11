package invoice

// Shipping returns the shipping cost in cents for a country and a weight.
func Shipping(country string, grams int, express bool) int {
	cost := 0
	if country == "FR" {
		cost = 490
	} else if country == "BE" || country == "LU" {
		cost = 690
	} else if country == "DE" || country == "NL" {
		cost = 790
	} else if country == "CA" {
		cost = 1890
	} else {
		cost = 2490
	}
	if grams > 1000 {
		cost += 200
	}
	if grams > 5000 {
		cost += 600
	}
	if grams > 20000 {
		cost += 1500
	}
	if express && country != "CA" {
		cost *= 2
	} else if express {
		cost += 900
	}
	if cost > 5000 && country == "FR" {
		cost = 5000
	}
	return cost
}
