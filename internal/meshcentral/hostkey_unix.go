//go:build !windows

package meshcentral

import "os/exec"

func hideConsole(*exec.Cmd) {}
