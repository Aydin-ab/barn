package watch

import (
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/model"
)

// A limit raised gets a harness.reset once its resets_at passes. One without resets_at, which Barn drops a day after
// raising it, and a task's on_limit record get none.
func TestResetsAreForLimitsWhoseResetTimePassed(t *testing.T) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	s := &state{last: model.NewDict(), raised: []*model.Dict{
		model.NewDict("account", "fake:work", "window", "5-hour", "resets_at", "2026-12-24T11:00:00+00:00"),
		model.NewDict("account", "fake:work", "window", "weekly", "resets_at", "2026-12-25T11:00:00+00:00"),
		model.NewDict("account", "fake:work", "window", "5-hour", "resets_at", "2026-12-24T11:00:00+00:00", "task", "a"),
		model.NewDict("account", "fake:second", "window", "5-hour", "resets_at", nil, "at", "2026-12-23T11:00:00+00:00"),
	}}
	got := resets(s, now)
	if len(got) != 1 {
		t.Fatalf("got %v", got)
	}
	e := got[0]
	if e.Kind != Reset || e.Source != "fake" || e.Account != "fake:work" || !model.Equal(e.Data, model.NewDict("window", "5-hour", "resets_at", "2026-12-24T11:00:00+00:00")) {
		t.Fatalf("got %+v", e)
	}
}
