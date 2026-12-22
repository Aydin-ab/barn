package clock

import (
	"testing"
	"time"
)

func TestSetFixesNowAndZeroUnfixes(t *testing.T) {
	at := time.Date(2026, 12, 18, 23, 0, 0, 0, time.FixedZone("", 3600))
	Set(at)
	if !Now().Equal(at) || Now().Location() != at.Location() {
		t.Fatalf("got %v", Now())
	}
	Set(time.Time{})
	if d := time.Since(Now()); d < 0 || d > time.Minute {
		t.Fatalf("real clock off by %v", d)
	}
	if Now().Nanosecond()%1000 != 0 {
		t.Fatal("not truncated to the microsecond")
	}
}
