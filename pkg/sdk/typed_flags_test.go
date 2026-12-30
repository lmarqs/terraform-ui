package sdk

import (
	"slices"
	"testing"
)

func TestTypedFlags_TurnedOn_ShouldLeaveAValueThatIsNoBooleanToTerraform(t *testing.T) {
	for _, tc := range []struct {
		typed TypedFlags
		want  bool
	}{
		{nil, false},
		{TypedFlags{"-auto-approve=true"}, true},
		{TypedFlags{"-auto-approve=1"}, true},
		{TypedFlags{"-auto-approve=false"}, false},
		{TypedFlags{"-auto-approve=true", "-auto-approve=false"}, false},
		{TypedFlags{"-auto-approve=maybe"}, true},
	} {
		if got := tc.typed.TurnedOn("auto-approve"); got != tc.want {
			t.Errorf("%q.TurnedOn() = %t, want %t", tc.typed, got, tc.want)
		}
	}
}

func TestTypedFlags_TurnedOn_ShouldReadASwitchWithoutAValueAsOn(t *testing.T) {
	for _, tc := range []struct {
		typed TypedFlags
		want  bool
	}{
		{TypedFlags{"-destroy"}, true},
		{TypedFlags{"--destroy"}, true},
		{TypedFlags{"-destroy", "-lock=false"}, true},
		{TypedFlags{"-destroy=false", "-destroy"}, true},
		{TypedFlags{"-destroy", "-destroy=false"}, false},
	} {
		if got := tc.typed.TurnedOn("destroy"); got != tc.want {
			t.Errorf("%q.TurnedOn() = %t, want %t", tc.typed, got, tc.want)
		}
	}
}

func TestTypedFlags_ShouldFindFlagsByTheirWholeName(t *testing.T) {
	typed := TypedFlags{"-var=a=1", "-var-file=f", "-lock", "-var=b="}

	if got, want := typed.Values("var"), []string{"a=1", "b="}; !slices.Equal(got, want) {
		t.Errorf("Values(var) = %q, want %q", got, want)
	}
	if got := (TypedFlags{"-var=a=1", "-out"}).Values("out"); got != nil {
		t.Errorf("Values(out) = %q for a flag that lacks its value, want none", got)
	}

	kept := typed.Keep(func(name string) bool { return name != "var" })

	if want := (TypedFlags{"-var-file=f", "-lock"}); !slices.Equal(kept, want) {
		t.Errorf("Keep() = %q, want %q", kept, want)
	}
	if want := (TypedFlags{"-var=a=1", "-var-file=f", "-lock", "-var=b="}); !slices.Equal(typed, want) {
		t.Errorf("Keep() changed its receiver to %q", typed)
	}
}

func TestTypedFlags_With_ShouldReplaceTheFlagBeforeTheDashes(t *testing.T) {
	typed := TypedFlags{"-get=true", "-lock", "-get=false", "--", "-get=x"}

	if got, want := typed.With("get", "a", "b"), (TypedFlags{"-lock", "-get=a", "-get=b", "--", "-get=x"}); !slices.Equal(got, want) {
		t.Errorf("With() = %q, want %q", got, want)
	}
	if got, want := typed.With("get"), (TypedFlags{"-lock", "--", "-get=x"}); !slices.Equal(got, want) {
		t.Errorf("With() of no value = %q, want %q", got, want)
	}
}

func TestTypedFlags_Split_ShouldDivideAtTheDashes(t *testing.T) {
	for name, tc := range map[string]struct{ typed, flags, after TypedFlags }{
		"none":         {TypedFlags{"-lock"}, TypedFlags{"-lock"}, nil},
		"dashes twice": {TypedFlags{"-lock", "--", "-new", "--", "x"}, TypedFlags{"-lock"}, TypedFlags{"-new", "--", "x"}},
	} {
		t.Run(name, func(t *testing.T) {
			if flags, after := tc.typed.Split(); !slices.Equal(flags, tc.flags) || !slices.Equal(after, tc.after) {
				t.Errorf("Split() = %q, %q, want %q, %q", flags, after, tc.flags, tc.after)
			}
		})
	}
}
