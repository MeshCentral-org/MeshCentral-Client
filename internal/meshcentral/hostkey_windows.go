package meshcentral

import (
	"os/exec"
	"syscall"
)

// hideConsole keeps a console program run by the app from flashing a window.
func hideConsole(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
