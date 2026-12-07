package money

import "testing"

func TestBase(t *testing.T) {
	for _, tc := range []struct{ amount, rate, want int64 }{{1, 1000000, 1}, {101, 1500000, 152}, {12345, 7123456, 87939}, {1000000000000, 1000000, 1000000000000}} {
		got, e := Base(tc.amount, tc.rate)
		if e != nil || got != tc.want {
			t.Fatalf("Base(%d,%d)=%d,%v want %d", tc.amount, tc.rate, got, e, tc.want)
		}
	}
	for _, tc := range [][2]int64{{0, 1000000}, {-1, 1}, {1000000000001, 1}, {1, 0}, {1000000000000, 1000000000}} {
		if _, e := Base(tc[0], tc[1]); e == nil {
			t.Fatal("accepted invalid amount/rate", tc)
		}
	}
}
