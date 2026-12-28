package meshcentral

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
)

// HostKeyAlias names a device's SSH server, or that of a host behind it, in
// known_hosts, port 0 for the usual one. Not by the device's name, and by
// port only if the user picked one: the server could change those to have a
// key of its own taken for a new device's. Hashed, IDs have characters with a
// meaning there.
func HostKeyAlias(nodeID, target string, port int) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%s %s %d", nodeID, target, port))
	return "mcc-" + hex.EncodeToString(sum[:8])
}

// knownHosts is another file than ~/.ssh/known_hosts for tests, ssh-keygen
// doesn't go by $HOME.
var knownHosts string

// ForgetHostKey removes what OpenSSH remembers under the aliases, and says
// whether there was something.
func ForgetHostKey(aliases ...string) (bool, error) {
	found := false
	for _, a := range aliases {
		run := func(op string) ([]byte, error) {
			args := []string{op, a}
			if knownHosts != "" {
				args = append(args, "-f", knownHosts)
			}
			cmd := exec.Command("ssh-keygen", args...)
			hideConsole(cmd)
			return cmd.CombinedOutput()
		}
		if _, err := run("-F"); errors.As(err, new(*exec.ExitError)) {
			continue // not there, or no file yet
		} else if err != nil {
			return found, err
		}
		if out, err := run("-R"); err != nil {
			return found, fmt.Errorf("unable to remove the SSH host key: %w: %s", err, out)
		}
		found = true
	}
	return found, nil
}
