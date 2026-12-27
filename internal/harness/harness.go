// Package harness is the one code interface an adapter implements to bring a harness to Barn.
package harness

import (
	"errors"
	"time"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

// Harness is an adapter for one harness. Build one with a Constructor.
//
// Stop, Resume, Send, Usage, Events and Running are optional: an adapter has one when it implements Stopper,
// Resumer, Sender, UsageReader, EventReader or StatusReader and its Probe's Capabilities name it.
type Harness interface {
	Name() string
	// Probe finds out: installed, signed in, version, capabilities and the harness.* event kinds it raises.
	Probe(account model.Account) (model.Probe, error)
	// Launch starts a background session and returns at once.
	Launch(spec model.LaunchSpec) (model.SessionRef, error)
	// AttachArgv is the command that opens the session in a terminal.
	AttachArgv(ref model.SessionRef) []string
}

// Constructor builds an adapter. settings is the config's [harness.<name>] table; runner runs every
// subprocess; cacheDir is a folder of the adapter's own under Barn's cache folder, for caches.
type Constructor func(settings map[string]any, runner run.Runner, cacheDir string) Harness

// Stopper is an adapter with the "stop" capability.
type Stopper interface {
	Stop(ref model.SessionRef) error
}

// MaybeSentError is a launch or resume that failed without the harness refusing it, such as a timeout: the prompt
// may have gone through, so sending it again could run it twice.
type MaybeSentError struct{ Err error }

func (e *MaybeSentError) Error() string { return e.Err.Error() }

func (e *MaybeSentError) Unwrap() error { return e.Err }

// ErrRunning is a Resume of a session that still runs, which Resume refuses rather than copy the session.
var ErrRunning = errors.New("the session is still running")

// Resumer is an adapter with the "resume" capability. Resume continues a session that has stopped, under its id,
// with spec's prompt. A session that still runs is ErrRunning, never a copy. Its error is a *MaybeSentError when
// the prompt may have gone through, such as to a copy the harness made anyway, so it mustn't be sent again.
type Resumer interface {
	Resume(ref model.SessionRef, spec model.LaunchSpec) (model.SessionRef, error)
}

// Sender is an adapter with the "send" capability. Send delivers spec's prompt into a session that still runs, as
// a message the session reads at its next turn, and leaves it running.
type Sender interface {
	Send(ref model.SessionRef, spec model.LaunchSpec) error
}

// UsageReader is an adapter with the "usage" capability; nil when it has no reading.
type UsageReader interface {
	Usage(account model.Account) (*model.Usage, error)
}

// EventReader is an adapter with the "events" capability: the harness's own events after since. barn watch
// raises harness.limit from Usage, so an adapter doesn't need Events for it.
type EventReader interface {
	Events(account model.Account, since time.Time) ([]model.Event, error)
}

// StatusReader is an adapter with the "status" capability, for a harness whose sessions run until stopped, so
// that one which no longer runs has ended. Running answers, in order, whether each of refs' sessions still runs,
// asking the harness once per account. It's an error when the harness can't tell.
type StatusReader interface {
	Running(refs ...model.SessionRef) ([]bool, error)
}

// Can reports whether h has an optional capability: declared in probe (when given) and implemented.
func Can(h Harness, capability string, probe *model.Probe) bool {
	if probe != nil && !probe.Capabilities[capability] {
		return false
	}
	switch capability {
	case "stop":
		_, ok := h.(Stopper)
		return ok
	case "resume":
		_, ok := h.(Resumer)
		return ok
	case "send":
		_, ok := h.(Sender)
		return ok
	case "usage":
		_, ok := h.(UsageReader)
		return ok
	case "events":
		_, ok := h.(EventReader)
		return ok
	case "status":
		_, ok := h.(StatusReader)
		return ok
	}
	return false
}
