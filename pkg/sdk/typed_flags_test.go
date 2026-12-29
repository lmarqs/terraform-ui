package sdk

import (
	"slices"
	"testing"
)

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
