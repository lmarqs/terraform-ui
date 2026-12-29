//go:build integration

package integration

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

func TestOutput_CI_PrintsValuesWithTerraformsDigits(t *testing.T) {
	dir := copyFixture(t, "outputs")

	stdout, stderr, err := runTfui("output", "-ci", "-project", dir)
	if err != nil {
		t.Fatalf("tfui output failed: %v\n%s", err, stderr)
	}

	want := strings.Join([]string{
		`big = 12345678901234567890123`,
		`fraction = 0.1234567890123456789012345`,
		`ids = ["a b"]`,
		`million = 1000000`,
		`nested = {"a":["<x> & y",null],"b":9007199254740993}`,
		`note = line1`,
		`line2`,
		`secret = (sensitive)`,
	}, "\n") + "\n"
	if stdout != want {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestOutput_JSON_MatchesTerraformByteForByte(t *testing.T) {
	dir := copyFixture(t, "outputs")
	terraform := exec.Command("terraform", "output", "-json")
	terraform.Dir = dir
	want, err := terraform.Output()
	if err != nil {
		t.Fatalf("terraform output failed: %v", err)
	}

	stdout, stderr, err := runTfui("output", "-json", "-project", dir)
	if err != nil {
		t.Fatalf("tfui output failed: %v\n%s", err, stderr)
	}

	if stdout != string(want) {
		t.Errorf("stdout = %q, want %q", stdout, want)
	}
}

func TestOutput_GivenANameOrRaw_ShouldAnswerAsTerraform(t *testing.T) {
	dir := copyFixture(t, "outputs")
	for _, args := range [][]string{
		{"note"},
		{"-raw", "note"},
		{"-json", "note"},
		{"-raw", "big"},
		{"ids"},
		{"secret"},
		{"-json", "secret"},
		{"nope"},
		{"-raw", "nope"},
		{"note", "big"},
		{"-raw"},
		{"-raw", "ids"},
		{"-raw", "-json", "note"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			var want, wantErr bytes.Buffer
			terraform := exec.Command("terraform", append([]string{"output", "-no-color"}, args...)...)
			terraform.Dir, terraform.Stdout, terraform.Stderr = dir, &want, &wantErr
			_ = terraform.Run()
			wantCode := terraform.ProcessState.ExitCode()

			stdout, stderr, err := runTfui(append([]string{"output", "-project", dir}, args...)...)

			if stdout != want.String() {
				t.Errorf("stdout = %q, want %q", stdout, want.String())
			}
			if wantCode == 0 && err != nil || wantCode != 0 && !isExitCode(err, wantCode) {
				t.Errorf("tfui ended with %v, want exit %d", err, wantCode)
			}
			if wantCode != 0 && !strings.Contains(stderr, wantErr.String()) {
				t.Errorf("stderr = %q, want it to hold %q", stderr, wantErr.String())
			}
		})
	}
}
