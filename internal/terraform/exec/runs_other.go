//go:build !linux

package exec

import "os/exec"

// TerraformHasOwnProcessGroup reports whether terraform runs in its own
// process group, so a terminal's Ctrl+C reaches tfui alone.
const TerraformHasOwnProcessGroup = false

func setOwnProcessGroup(*exec.Cmd) {}
