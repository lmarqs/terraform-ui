package sdk

import (
	"reflect"
	"testing"
)

func TestPins_Count(t *testing.T) {
	tests := []struct {
		name string
		pins Pins
		want int
	}{
		{"nil", nil, 0},
		{"empty", Pins{}, 0},
		{"populated", Pins{"a", "b"}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.pins.Count(); got != tt.want {
				t.Errorf("Count() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestPins_HasAny(t *testing.T) {
	tests := []struct {
		name string
		pins Pins
		want bool
	}{
		{"nil", nil, false},
		{"empty", Pins{}, false},
		{"populated", Pins{"a"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.pins.HasAny(); got != tt.want {
				t.Errorf("HasAny() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPins_Contains(t *testing.T) {
	tests := []struct {
		name    string
		pins    Pins
		address string
		want    bool
	}{
		{"nil receiver", nil, "a", false},
		{"empty", Pins{}, "a", false},
		{"present", Pins{"a", "b"}, "b", true},
		{"absent", Pins{"a", "b"}, "c", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.pins.Contains(tt.address); got != tt.want {
				t.Errorf("Contains(%q) = %v, want %v", tt.address, got, tt.want)
			}
			if got := tt.pins.Lookup()(tt.address); got != tt.want {
				t.Errorf("Lookup()(%q) = %v, want %v", tt.address, got, tt.want)
			}
		})
	}
}

func TestPins_Toggle_WhenGivenGroups(t *testing.T) {
	tests := []struct {
		name      string
		pins      Pins
		addresses []string
		want      Pins
	}{
		{
			name:      "single absent address is added",
			pins:      Pins{"a"},
			addresses: []string{"b"},
			want:      Pins{"a", "b"},
		},
		{
			name:      "single present address is removed",
			pins:      Pins{"a", "b", "c"},
			addresses: []string{"b"},
			want:      Pins{"a", "c"},
		},
		{
			name:      "address added to an empty set",
			pins:      nil,
			addresses: []string{"x"},
			want:      Pins{"x"},
		},
		{
			name:      "wholly unpinned group is added in order",
			pins:      Pins{"a"},
			addresses: []string{"b", "c"},
			want:      Pins{"a", "b", "c"},
		},
		{
			name:      "wholly pinned group is removed",
			pins:      Pins{"a", "b", "c"},
			addresses: []string{"b", "c"},
			want:      Pins{"a"},
		},
		{
			name:      "partly pinned group adds only what is missing",
			pins:      Pins{"b"},
			addresses: []string{"a", "b", "c"},
			want:      Pins{"b", "a", "c"},
		},
		{
			name:      "repeated addresses are added once",
			addresses: []string{"a", "a"},
			want:      Pins{"a"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := tt.pins.Clone()
			got := tt.pins.Toggle(tt.addresses...)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("Toggle(%v) = %v, want %v", tt.addresses, got, tt.want)
			}
			if !reflect.DeepEqual(tt.pins, before) {
				t.Errorf("receiver mutated: %v, want %v", tt.pins, before)
			}
		})
	}
}

func TestPins_Clone_NilStaysNil(t *testing.T) {
	var original Pins
	got := original.Clone()
	if got != nil {
		t.Errorf("Clone(nil) = %v, want nil", got)
	}
}

func TestPins_Clone_IsIndependent(t *testing.T) {
	original := Pins{"a", "b"}
	clone := original.Clone()
	if !reflect.DeepEqual(clone, original) {
		t.Fatalf("Clone() = %v, want %v", clone, original)
	}
	clone[0] = "X"
	if original[0] != "a" {
		t.Errorf("mutating clone affected original: %v", original)
	}
}

func TestPins_Lookup_AnswersFromTheSet(t *testing.T) {
	lookup := Pins{"a", "b"}.Lookup()
	if !lookup("a") {
		t.Error("Lookup()(a) = false, want true")
	}
	if lookup("c") {
		t.Error("Lookup()(c) = true, want false")
	}
}

func TestPins_Lookup_WhenEmpty_ReportsNothingPinned(t *testing.T) {
	var p Pins
	if p.Lookup()("a") {
		t.Error("Lookup()(a) on empty pins = true, want false")
	}
}

func TestPins_Without(t *testing.T) {
	pins := Pins{"aws_instance.web", "aws_instance.web[5]", "aws_instance.db"}
	got := pins.Without(Pins{"aws_instance.web[5]"})
	if want := (Pins{"aws_instance.web", "aws_instance.db"}); !reflect.DeepEqual(got, want) {
		t.Errorf("Without() = %q, want %q: it removes exactly the pins named", got, want)
	}
	if len(pins) != 3 {
		t.Errorf("receiver mutated: %q", pins)
	}
}
