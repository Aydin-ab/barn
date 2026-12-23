package harness

import (
	"slices"
	"testing"
	"time"

	"github.com/Aydin-ab/barn/internal/model"
	"github.com/Aydin-ab/barn/internal/run"
)

type basic struct{}

func (basic) Name() string { return "basic" }
func (basic) Probe(model.Account) (model.Probe, error) {
	return model.Probe{Installed: true}, nil
}
func (basic) Launch(spec model.LaunchSpec) (model.SessionRef, error) {
	return model.SessionRef{Harness: "basic", Account: spec.Account.Name, ID: "1"}, nil
}
func (basic) AttachArgv(ref model.SessionRef) []string { return []string{"attach", ref.ID} }

type full struct{ basic }

func (full) Stop(model.SessionRef) error { return nil }
func (full) Resume(ref model.SessionRef, _ model.LaunchSpec) (model.SessionRef, error) {
	return ref, nil
}
func (full) Fork(ref model.SessionRef, _ model.LaunchSpec) (model.SessionRef, error) {
	return ref, nil
}
func (full) Usage(model.Account) (*model.Usage, error)   { return nil, nil }
func (full) Running(...model.SessionRef) ([]bool, error) { return nil, nil }
func (full) Events(model.Account, time.Time) ([]model.Event, error) {
	return nil, nil
}

func TestCan(t *testing.T) {
	for _, c := range model.Capabilities {
		if Can(basic{}, c, nil) {
			t.Errorf("basic can %s", c)
		}
		if !Can(full{}, c, nil) {
			t.Errorf("full can't %s", c)
		}
	}
	probe := &model.Probe{Capabilities: map[string]bool{"stop": true}}
	if !Can(full{}, "stop", probe) || Can(full{}, "resume", probe) || Can(basic{}, "stop", probe) {
		t.Fatal("probe not respected")
	}
	if Can(full{}, "fly", nil) {
		t.Fatal("unknown capability")
	}
}

func TestConstructorBuildsAHarness(t *testing.T) {
	var build Constructor = func(settings map[string]any, runner run.Runner, cacheDir string) Harness { return full{} }
	h := build(map[string]any{}, &run.ScriptedRunner{}, t.TempDir())
	ref, err := h.Launch(model.LaunchSpec{Account: model.Account{Harness: "basic", Name: "work"}})
	if err != nil || ref.On() != "basic:work" || h.AttachArgv(ref)[1] != "1" || h.Name() != "basic" {
		t.Fatalf("got %+v %v", ref, err)
	}
}

func TestCanTellWhetherASessionRuns(t *testing.T) {
	if !slices.Contains(model.Capabilities, "status") {
		t.Fatal("status isn't a capability")
	}
	if !Can(full{}, "status", nil) || Can(basic{}, "status", nil) {
		t.Fatal("status follows the StatusReader interface")
	}
}
