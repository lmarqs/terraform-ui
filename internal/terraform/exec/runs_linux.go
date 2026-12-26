package exec

import (
	"os/exec"
	"syscall"
)

// TerraformHasOwnProcessGroup reports whether terraform runs in its own
// process group, so a terminal's Ctrl+C reaches tfui alone. terraform-exec
// sets Setpgid only on Linux.
const TerraformHasOwnProcessGroup = true

// setOwnProcessGroup runs a command tfui starts itself as terraform-exec runs
// its own. A second Ctrl+C makes terraform exit without releasing the lock.
func setOwnProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
}
