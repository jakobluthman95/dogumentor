package version

import "testing"

func TestCompare(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.6.0", "0.7.0", -1},
		{"0.7.0", "v0.7.0+dirty", 0},
		{"v0.10.0", "v0.9.9", 1},
		{"dev", "0.1.0", -1},
		{"dgm v0.6.0-dirty", "0.6.0", 0},
	}
	for _, c := range cases {
		if got := Compare(c.a, c.b); got != c.want {
			t.Errorf("Compare(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}
