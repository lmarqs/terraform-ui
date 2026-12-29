package sdk

import (
	"reflect"
	"testing"
)

func TestContext_PlanOptions_ShouldHoldThePinsAndTheExtraArgs(t *testing.T) {
	ctx := &Context{
		Pins:      []string{"aws_instance.web"},
		ExtraArgs: []string{"-no-color"},
	}

	opts := ctx.PlanOptions()

	if !reflect.DeepEqual(opts.Targets, []string{"aws_instance.web"}) {
		t.Errorf("Targets = %v, want [aws_instance.web]", opts.Targets)
	}
	if !reflect.DeepEqual(opts.ExtraArgs, []string{"-no-color"}) {
		t.Errorf("ExtraArgs = %v, want [-no-color]", opts.ExtraArgs)
	}
}

func TestContext_PlanOptions_GivenTypedFlags_ShouldHoldTheirTargetsAfterThePinsAndTheirLastPlanFile(t *testing.T) {
	ctx := &Context{
		Pins:              Pins{"a.pin", "a.both"},
		TerraformSettings: TerraformSettings{Typed: TypedFlags{"-target=a.both", "-out=x", "-lock", "-target=a.typed", "-out=y"}},
	}

	opts := ctx.PlanOptions()

	if want := []string{"a.pin", "a.both", "a.typed"}; !reflect.DeepEqual(opts.Targets, want) {
		t.Errorf("Targets = %v, want %v", opts.Targets, want)
	}
	if opts.PlanFile != "y" {
		t.Errorf("PlanFile = %q, want y", opts.PlanFile)
	}
}

func TestContext_PlanOptions_GivenAPlanFileInTheExtraArgs_ShouldHoldTheLast(t *testing.T) {
	for name, extra := range map[string][]string{
		"-out=FILE":    {"-out=new"},
		"--out=FILE":   {"--out=new"},
		"-out FILE":    {"-lock", "-out", "new"},
		"--out FILE":   {"--out", "new", "-lock"},
		"the last one": {"-out", "x", "--out=new"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := &Context{ExtraArgs: extra, TerraformSettings: TerraformSettings{Typed: TypedFlags{"-out=old"}}}

			if got := ctx.PlanOptions().PlanFile; got != "new" {
				t.Errorf("PlanFile = %q, want new", got)
			}
		})
	}
}

func TestContext_ApplyOptions_ShouldHoldTheExtraArgs(t *testing.T) {
	ctx := &Context{
		ExtraArgs: []string{"-compact-warnings"},
	}

	opts := ctx.ApplyOptions()

	if !reflect.DeepEqual(opts.ExtraArgs, []string{"-compact-warnings"}) {
		t.Errorf("ExtraArgs = %v, want [-compact-warnings]", opts.ExtraArgs)
	}
}

func TestContext_WithPins_ShouldReturnFreshSnapshotWithoutMutatingOriginal(t *testing.T) {
	original := &Context{
		WorkingDir: "/tmp/project",
		Workspace:  WorkspaceDefault,
		Pins:       Pins{"aws_instance.original"},
		TerraformSettings: TerraformSettings{
			VarFiles:    []string{"common.tfvars"},
			Vars:        map[string]string{"env": "prod"},
			Parallelism: "5",
		},
	}

	next := original.WithPins(Pins{"aws_instance.new"})

	if next == original {
		t.Fatal("WithPins returned the same pointer; should be a fresh snapshot")
	}
	if !reflect.DeepEqual(original.Pins, Pins{"aws_instance.original"}) {
		t.Errorf("original mutated: Pins = %v", original.Pins)
	}
	if !reflect.DeepEqual(next.Pins, Pins{"aws_instance.new"}) {
		t.Errorf("next.Pins = %v, want [aws_instance.new]", next.Pins)
	}
	if next.WorkingDir != original.WorkingDir {
		t.Errorf("next.WorkingDir = %q, want %q", next.WorkingDir, original.WorkingDir)
	}
	if next.Workspace != original.Workspace {
		t.Errorf("next.Workspace = %v, want %v", next.Workspace, original.Workspace)
	}
	if !reflect.DeepEqual(next.TerraformSettings, original.TerraformSettings) {
		t.Errorf("next's settings = %+v, want %+v", next.TerraformSettings, original.TerraformSettings)
	}
}

func TestContext_TogglePin_ShouldAddWhenAbsent(t *testing.T) {
	ctx := &Context{WorkingDir: "/p", Pins: Pins{"a"}}
	next := ctx.TogglePins("b")
	if !reflect.DeepEqual(next.Pins, Pins{"a", "b"}) {
		t.Errorf("TogglePin add: Pins = %v, want [a b]", next.Pins)
	}
	if !reflect.DeepEqual(ctx.Pins, Pins{"a"}) {
		t.Errorf("original mutated: Pins = %v", ctx.Pins)
	}
}

func TestContext_TogglePin_ShouldRemoveWhenPresent(t *testing.T) {
	ctx := &Context{WorkingDir: "/p", Pins: Pins{"a", "b", "c"}}
	next := ctx.TogglePins("b")
	if !reflect.DeepEqual(next.Pins, Pins{"a", "c"}) {
		t.Errorf("TogglePin remove: Pins = %v, want [a c]", next.Pins)
	}
	if !reflect.DeepEqual(ctx.Pins, Pins{"a", "b", "c"}) {
		t.Errorf("original mutated: Pins = %v", ctx.Pins)
	}
}

func TestContext_TogglePin_ShouldHandleEmptyPins(t *testing.T) {
	ctx := &Context{WorkingDir: "/p"}
	next := ctx.TogglePins("x")
	if !reflect.DeepEqual(next.Pins, Pins{"x"}) {
		t.Errorf("TogglePin on empty: Pins = %v, want [x]", next.Pins)
	}
}

func TestContext_PlanOptions_GivenEmptyContext_ShouldReturnEmptyOptions(t *testing.T) {
	ctx := &Context{}
	opts := ctx.PlanOptions()
	if !reflect.DeepEqual(opts, PlanOptions{}) {
		t.Errorf("empty Context PlanOptions = %+v, want zero values", opts)
	}
}

func TestContext_PlanOptions_GivenNilReceiver_ShouldReturnZeroValue(t *testing.T) {
	var ctx *Context
	opts := ctx.PlanOptions()
	if !reflect.DeepEqual(opts, PlanOptions{}) {
		t.Errorf("nil receiver PlanOptions = %+v, want zero PlanOptions", opts)
	}
}

func TestContext_ApplyOptions_GivenNilReceiver_ShouldReturnZeroValue(t *testing.T) {
	var ctx *Context
	opts := ctx.ApplyOptions()
	if !reflect.DeepEqual(opts, ApplyOptions{}) {
		t.Errorf("nil receiver ApplyOptions = %+v, want zero ApplyOptions", opts)
	}
}

func TestContextChangedEvent_OnlyPinsChanged_ShouldReportTrueWhenReasonIsPins(t *testing.T) {
	prev := &Context{WorkingDir: "/p", Workspace: NewWorkspace("ws"), Pins: []string{"a"}}
	next := &Context{WorkingDir: "/p", Workspace: NewWorkspace("ws"), Pins: []string{"a", "b"}}

	ev := ContextChangedEvent{Prev: prev, Next: next, Reason: ContextPinsChanged}
	if !ev.OnlyPinsChanged() {
		t.Error("OnlyPinsChanged() = false; want true when Reason is ContextPinsChanged")
	}
}

func TestContextChangedEvent_OnlyPinsChanged_ShouldReportTrueWhenReasonIsPinsPruned(t *testing.T) {
	ev := ContextChangedEvent{Next: &Context{WorkingDir: "/p"}, Reason: ContextPinsPruned}
	if !ev.OnlyPinsChanged() {
		t.Error("OnlyPinsChanged() = false; want true when Reason is ContextPinsPruned")
	}
}

func TestContextChangedEvent_OnlyPinsChanged_ShouldReportFalseWhenReasonIsSwitched(t *testing.T) {
	prev := &Context{WorkingDir: "/old", Workspace: NewWorkspace("ws")}
	next := &Context{WorkingDir: "/new", Workspace: NewWorkspace("ws")}

	ev := ContextChangedEvent{Prev: prev, Next: next, Reason: ContextSwitched}
	if ev.OnlyPinsChanged() {
		t.Error("OnlyPinsChanged() = true; want false for a chdir/workspace switch")
	}
}

// Regression for #37: a same-chdir re-selection goes through the switch path
// (which also nulls pins), so Prev and Next share WorkingDir+Workspace while
// pins differ. The old diff-based check misread this as a pins-only change and
// skipped the full reset. Provenance (Reason=ContextSwitched) fixes it.
func TestContextChangedEvent_OnlyPinsChanged_ShouldReportFalseOnSameChdirReselection(t *testing.T) {
	prev := &Context{WorkingDir: "/p", Workspace: NewWorkspace("ws"), Pins: []string{"a"}}
	next := &Context{WorkingDir: "/p", Workspace: NewWorkspace("ws")} // pins dropped by rebuild

	ev := ContextChangedEvent{Prev: prev, Next: next, Reason: ContextSwitched}
	if ev.OnlyPinsChanged() {
		t.Error("OnlyPinsChanged() = true; want false — a same-chdir re-selection is a switch, not a pin change")
	}
}

func TestContextChangedEvent_OnlyPinsChanged_ShouldReportFalseForZeroReason(t *testing.T) {
	// The zero value defaults to ContextSwitched: any event built without an
	// explicit reason is treated as a full reset.
	ev := ContextChangedEvent{Next: &Context{WorkingDir: "/p"}}
	if ev.OnlyPinsChanged() {
		t.Error("OnlyPinsChanged() = true for zero-value Reason; want false (defaults to switch)")
	}
}

// bindingService counts how often it is bound, and to what.
type bindingService struct {
	Service
	bound []TerraformSettings
}

func (s *bindingService) WithSettings(settings TerraformSettings) Service {
	s.bound = append(s.bound, settings)
	return &bindingService{}
}

func TestContext_WithSettings_ShouldSetThemAndBindTheServiceInAFreshSnapshot(t *testing.T) {
	settings := TerraformSettings{
		VarFiles:    []string{"next.tfvars"},
		Vars:        map[string]string{"env": "next"},
		Parallelism: "7",
		Lock:        LockDisabled,
		LockTimeout: "9s",
	}
	svc := &bindingService{}
	original := &Context{
		WorkingDir:        "/p",
		Service:           svc,
		Pins:              Pins{"aws_instance.web"},
		ExtraArgs:         []string{"-no-color"},
		TerraformSettings: TerraformSettings{VarFiles: []string{"old.tfvars"}, Vars: map[string]string{"old": "1"}, Parallelism: "2", Lock: LockEnabled, LockTimeout: "1s"},
	}
	before := *original

	next := original.WithSettings(settings)

	if !reflect.DeepEqual(*original, before) || original.Service != Service(svc) {
		t.Errorf("the receiver changed: %+v, want %+v", *original, before)
	}
	if !reflect.DeepEqual(next.TerraformSettings, settings) {
		t.Errorf("settings = %+v, want %+v", next.TerraformSettings, settings)
	}
	if !reflect.DeepEqual(svc.bound, []TerraformSettings{settings}) {
		t.Errorf("the service was bound to %+v, want once to %+v", svc.bound, settings)
	}
	if next.Service == original.Service {
		t.Error("the new Context has the unbound service")
	}
	if next.WorkingDir != "/p" || !reflect.DeepEqual(next.Pins, original.Pins) || !reflect.DeepEqual(next.ExtraArgs, original.ExtraArgs) {
		t.Errorf("next = %+v, want the receiver's directory, pins and extra args", next)
	}
}

func TestContext_WithSettings_GivenNoService_ShouldKeepNone(t *testing.T) {
	next := (&Context{}).WithSettings(TerraformSettings{Parallelism: "3"})
	if next.Service != nil || next.Parallelism != "3" {
		t.Errorf("next = %+v, want parallelism 3 and no service", next)
	}
}
