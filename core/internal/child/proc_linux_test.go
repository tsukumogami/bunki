package child

import "testing"

func TestStatusUID(t *testing.T) {
	t.Parallel()
	for status, want := range map[string]int{
		"Name:\tx\nUid:\t1000\t1000\t1000\t1000\nGid:\t5\t5\t5\t5\n": 1000,
		"Uid:\t1000\t0\t0\t0\n": -1,
		"Uid:\t1000\n":          -1,
		"Uid:\tx\tx\tx\tx\n":    -1,
		"":                      -1,
	} {
		if got := statusUID(status); got != want {
			t.Errorf("%q reads as %d", status, got)
		}
	}
}
