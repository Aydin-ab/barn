// Package clock is Barn's only source of the current time, so tests can fix it.
package clock

import (
	"sync"
	"time"
)

var (
	mu    sync.Mutex
	fixed time.Time
)

// Now is the current local time, to the microsecond, or the time Set fixed.
func Now() time.Time {
	mu.Lock()
	at := fixed
	mu.Unlock()
	if !at.IsZero() {
		return at
	}
	return time.Now().Truncate(time.Microsecond)
}

// Set fixes Now at a time. The zero time goes back to the real clock.
func Set(at time.Time) {
	mu.Lock()
	fixed = at
	mu.Unlock()
}
