package agent

import "testing"

func TestIntentRoundAddCapScalesWithIdleWorkers(t *testing.T) {
	cases := []struct {
		name                   string
		limit, workers, active int
		want                   int
	}{
		{"disabled", 0, 58, 6, -1},
		{"queue full", 10, 8, 10, 0},
		{"58 workers idle", 58, 58, 6, 16},
		{"58 workers half", 58, 58, 40, 16},
		{"58 workers nearly full", 58, 58, 54, 4},
		{"small worker pool fills headroom", 10, 8, 6, 2},
		{"worker over-subscribed", 10, 8, 8, 1},
		{"worker count unknown", 8, 0, 2, 3},
	}
	for _, tc := range cases {
		if got := intentRoundAddCapFor(tc.limit, tc.workers, tc.active); got != tc.want {
			t.Errorf("%s: intentRoundAddCapFor(%d,%d,%d)=%d, want %d",
				tc.name, tc.limit, tc.workers, tc.active, got, tc.want)
		}
	}
}
