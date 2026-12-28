package response

import "testing"

func TestRupiahNegativeShiftDifference(t *testing.T) {
	for _, test := range []struct {
		amount   int64
		expected string
	}{
		{-100, "Rp -100"}, {-1000, "Rp -1.000"}, {-100000, "Rp -100.000"}, {0, "Rp 0"}, {100000, "Rp 100.000"},
	} {
		if actual := Rupiah(test.amount); actual != test.expected {
			t.Fatalf("%d: %s, want %s", test.amount, actual, test.expected)
		}
	}
}
