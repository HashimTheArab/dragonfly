package item

import (
	"testing"
	"time"
)

func TestFuelInfo_Needed(t *testing.T) {
	for _, test := range []struct {
		name        string
		duration    time.Duration
		count, want int
	}{
		{"nothing to smelt", 80 * time.Second, 0, 0},
		{"one item", 80 * time.Second, 1, 1},
		{"full piece", 80 * time.Second, 8, 1},
		{"next piece", 80 * time.Second, 9, 2},
		{"short fuel", 15 * time.Second, 64, 43},
		{"not fuel", 0, 64, 0},
	} {
		if got := newFuelInfo(test.duration).Needed(test.count); got != test.want {
			t.Errorf("%s: Needed(%d) = %d, want %d", test.name, test.count, got, test.want)
		}
	}
}
