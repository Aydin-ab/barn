// Package contract is the contract every harness adapter passes. An adapter's contract test names its subjects,
// such as the adapter on a recorded runner and on a real account, and how a case's sessions are cleaned up, then
// runs every case on each subject with Run.
package contract

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Aydin-ab/barn/internal/harness"
	"github.com/Aydin-ab/barn/internal/model"
)

// Subject is an adapter under test: its harness, the account it runs on, a folder to launch in, and the sessions
// the case created, which the suite's CleanUp ends.
type Subject struct {
	Harness  harness.Harness
	Account  model.Account
	Folder   string
	Sessions *[]model.SessionRef
}

// Suite is one adapter's contract test: each subject by name, run in the order of Names, and the CleanUp that
// ends each case.
type Suite struct {
	Names    []string
	Subjects map[string]func(*testing.T) Subject
	CleanUp  func(*testing.T, Subject)
}

// Run runs every case on every subject, as subtests named after the case, then the subject.
func Run(t *testing.T, s Suite) {
	cases := []struct {
		name  string
		check func(*testing.T, Subject)
	}{
		{"probe", probeCase},
		{"launch", launchCase},
		{"attach-argv", attachArgvCase},
		{"declared-capabilities-exist", declaredCapabilitiesCase},
		{"stop", stopCase},
		{"resume", resumeCase},
		{"resume-running", resumeRunningCase},
		{"usage", usageCase},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { s.Each(t, c.check) })
	}
}

// Each runs check on every subject, as a subtest named after it, and cleans up the sessions it created.
func (s Suite) Each(t *testing.T, check func(*testing.T, Subject)) {
	for _, name := range s.Names {
		t.Run(name, func(t *testing.T) {
			sub := s.Subjects[name](t)
			sub.Sessions = &[]model.SessionRef{}
			t.Cleanup(func() { s.CleanUp(t, sub) })
			check(t, sub)
		})
	}
}

// Spec is the launch spec of a case's prompt, in the subject's folder.
func Spec(s Subject, prompt string) model.LaunchSpec {
	return model.LaunchSpec{Account: s.Account, Folder: s.Folder, Prompt: prompt, Name: "barn-contract"}
}

// CheckRef fails the test when ref isn't one the subject's launch gives.
func CheckRef(t *testing.T, s Subject, ref model.SessionRef) {
	t.Helper()
	if ref.Harness != s.Harness.Name() || ref.Account != s.Account.Name || ref.ID == "" || ref.StartedAt.IsZero() {
		t.Errorf("bad ref %s", model.Dumps(ref.ToDict()))
	}
}

// Probe is the subject's probe of its account.
func Probe(t *testing.T, s Subject) model.Probe {
	t.Helper()
	p, err := s.Harness.Probe(s.Account)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Launch launches prompt on the subject and keeps the session for the cleanup.
func Launch(t *testing.T, s Subject, prompt string) model.SessionRef {
	t.Helper()
	ref, err := s.Harness.Launch(Spec(s, prompt))
	if err != nil {
		t.Fatal(err)
	}
	Keep(s, ref)
	return ref
}

// Keep records a session the case created, such as a launch, a resume or a copy, for the cleanup.
func Keep(s Subject, ref model.SessionRef) {
	*s.Sessions = append(*s.Sessions, ref)
}

func probeCase(t *testing.T, s Subject) {
	p := Probe(t, s)
	for c, in := range p.Capabilities {
		if in && !slices.Contains(model.Capabilities, c) {
			t.Errorf("unknown capability %s", c)
		}
	}
	for kind, in := range p.EventKinds {
		if in && !strings.HasPrefix(kind, "harness.") {
			t.Errorf("event kind %s", kind)
		}
	}
}

func launchCase(t *testing.T, s Subject) {
	CheckRef(t, s, Launch(t, s, "Reply ok."))
}

func attachArgvCase(t *testing.T, s Subject) {
	if argv := s.Harness.AttachArgv(Launch(t, s, "Reply ok.")); len(argv) == 0 {
		t.Error("empty attach argv")
	}
}

func declaredCapabilitiesCase(t *testing.T, s Subject) {
	p := Probe(t, s)
	for c, in := range p.Capabilities {
		if in && !harness.Can(s.Harness, c, &p) {
			t.Errorf("declares %s but can't", c)
		}
	}
}

func stopCase(t *testing.T, s Subject) {
	p := Probe(t, s)
	if !harness.Can(s.Harness, "stop", &p) {
		t.Skip("no stop")
	}
	if err := s.Harness.(harness.Stopper).Stop(Launch(t, s, "Reply ok.")); err != nil {
		t.Fatal(err)
	}
}

func resumeCase(t *testing.T, s Subject) {
	p := Probe(t, s)
	if !harness.Can(s.Harness, "resume", &p) {
		t.Skip("no resume")
	}
	ref := Launch(t, s, "Reply ok.")
	if harness.Can(s.Harness, "stop", &p) {
		if err := s.Harness.(harness.Stopper).Stop(ref); err != nil {
			t.Fatal(err)
		}
	}
	resumed, err := s.Harness.(harness.Resumer).Resume(ref, Spec(s, "Reply ok again."))
	if err != nil {
		t.Fatal(err)
	}
	Keep(s, resumed)
	CheckRef(t, s, resumed)
	if resumed.ID != ref.ID {
		t.Errorf("resumed %s, launched %s", resumed.ID, ref.ID)
	}
}

// resumeRunningCase resumes a session that still runs: the adapter refuses it rather than copy it.
func resumeRunningCase(t *testing.T, s Subject) {
	p := Probe(t, s)
	if !harness.Can(s.Harness, "resume", &p) {
		t.Skip("no resume")
	}
	ref := Launch(t, s, "Count slowly to twenty, one number per line.")
	if _, err := s.Harness.(harness.Resumer).Resume(ref, Spec(s, "Reply ok.")); !errors.Is(err, harness.ErrRunning) {
		t.Fatal(err)
	}
}

func usageCase(t *testing.T, s Subject) {
	p := Probe(t, s)
	if !harness.Can(s.Harness, "usage", &p) {
		t.Skip("no usage")
	}
	if _, err := s.Harness.(harness.UsageReader).Usage(s.Account); err != nil {
		t.Fatal(err)
	}
}
