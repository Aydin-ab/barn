package commands

import (
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/accounts"
	"github.com/Aydin-ab/barn/internal/app"
	"github.com/Aydin-ab/barn/internal/config"
	"github.com/Aydin-ab/barn/internal/model"
)

func swap[T any](t *testing.T, target *T, value T) {
	t.Helper()
	old := *target
	*target = value
	t.Cleanup(func() { *target = old })
}

// SetLoad makes every command work through b until the test ends.
func SetLoad(t *testing.T, b *app.Barn) {
	swap(t, &load, func(*Args) (*app.Barn, error) { return b, nil })
}

// SetLive makes barn status --live draw frames frames and then stop as at a Ctrl-C, with no wait between them. It
// returns the waits the live loop asked for, in order.
func SetLive(t *testing.T, frames int) *[]time.Duration {
	var waits []time.Duration
	var stop chan struct{}
	drawn := 0
	swap(t, &interrupted, func() (<-chan struct{}, func()) {
		stop, drawn = make(chan struct{}), 0
		return stop, func() {}
	})
	swap(t, &wait, func(d time.Duration) <-chan time.Time {
		waits = append(waits, d)
		drawn++
		next := make(chan time.Time, 1)
		if drawn < frames {
			next <- time.Time{}
		} else {
			close(stop)
		}
		return next
	})
	return &waits
}

// SetWhich replaces the PATH lookup until the test ends.
func SetWhich(t *testing.T, f func(string) string) { swap(t, &which, f) }

// SetAccountView replaces accounts.View until the test ends.
func SetAccountView(t *testing.T, f func(*app.Barn, model.Account, bool, bool) (accounts.AccountView, error)) {
	swap(t, &accountView, f)
}

// SetInterrupted makes the next Ctrl-C come when stop is closed.
func SetInterrupted(t *testing.T, stop <-chan struct{}) {
	swap(t, &interrupted, func() (<-chan struct{}, func()) { return stop, func() {} })
}

// ShellCheck is doctor's check of a shell handler written as command, outside any recipe.
func ShellCheck(name, command string) *model.Dict {
	return shellCheck(name, config.HandlerSpec{Kind: "shell", Value: command})
}

var ShellCheckSpec = shellCheck

// SetFollowPoll sets how often --follow looks for new events until the test ends.
func SetFollowPoll(t *testing.T, poll time.Duration) { swap(t, &followPoll, poll) }

var Installed = installed
var Label = label
