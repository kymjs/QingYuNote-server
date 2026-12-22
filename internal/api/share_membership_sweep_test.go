package api

import (
	"testing"
	"time"
)

func TestNextShareMembershipSweepAt(t *testing.T) {
	loc := shareSweepLocation()
	now := time.Date(2026, 12, 22, 22, 58, 0, 0, loc)
	next := nextShareMembershipSweepAt(now)
	want := time.Date(2026, 12, 23, 0, 5, 0, 0, loc)
	if !next.Equal(want) {
		t.Fatalf("next=%s want=%s", next, want)
	}
	afterTodaySweep := time.Date(2026, 12, 23, 0, 6, 0, 0, loc)
	next = nextShareMembershipSweepAt(afterTodaySweep)
	want = time.Date(2026, 12, 24, 0, 5, 0, 0, loc)
	if !next.Equal(want) {
		t.Fatalf("after today's sweep next=%s want=%s", next, want)
	}
}
