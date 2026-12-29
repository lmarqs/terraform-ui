package main

import "testing"

func TestPassthroughWarning_WhenArgsAndMode_ShouldWarnOnlyForLiveRunsThatIgnoreThem(t *testing.T) {
	tests := []struct {
		name      string
		verb      string
		extraArgs []string
		recording bool
		want      string
	}{
		{name: "no args on a live run", verb: "init", extraArgs: nil, recording: false, want: ""},
		{name: "no args on a recording run", verb: "init", extraArgs: nil, recording: true, want: ""},
		{
			name:      "args on a recording run",
			verb:      "init",
			extraArgs: []string{"-compact-warnings", "-no-color"},
			recording: true,
			want:      "",
		},
		{
			name:      "args on a live run",
			verb:      "init",
			extraArgs: []string{"-compact-warnings", "-no-color"},
			recording: false,
			want:      "warning: ignoring arguments after --: -compact-warnings -no-color; only a -macro or -dry-run run records them\n",
		},
		{name: "plan passes them on", verb: "plan", extraArgs: []string{"-x"}},
		{name: "apply passes them on", verb: "apply", extraArgs: []string{"-x"}},
		{name: "no command passes them on", verb: "tfui", extraArgs: []string{"-x"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := passthroughWarning(tt.verb, tt.extraArgs, tt.recording)
			if got != tt.want {
				t.Errorf("passthroughWarning(%q, %q, %v) = %q, want %q", tt.verb, tt.extraArgs, tt.recording, got, tt.want)
			}
		})
	}
}
