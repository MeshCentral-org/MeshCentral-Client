package meshcentral

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Each device, host behind it and port asked for has a host key of its own.
func TestHostKeyAlias(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range []struct {
		id, target string
		port       int
	}{{"node//a", "", 0}, {"node//b", "", 0}, {"node//a", "192.0.2.1", 0}, {"node//a", "", 2222}} {
		alias := HostKeyAlias(c.id, c.target, c.port)
		if seen[alias] {
			t.Errorf("%+v: %q isn't its own", c, alias)
		}
		seen[alias] = true
	}
}

func TestForgetHostKey(t *testing.T) {
	if _, err := exec.LookPath("ssh-keygen"); err != nil {
		t.Skip("no ssh-keygen")
	}
	knownHosts = filepath.Join(t.TempDir(), "known_hosts")
	t.Cleanup(func() { knownHosts = "" })
	a, b := HostKeyAlias("node//a", "", 0), HostKeyAlias("node//b", "", 0)
	if found, err := ForgetHostKey(a); found || err != nil {
		t.Errorf("without a file: %v, %v", found, err)
	}
	const key = " ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIDlQVts4ZbKHNKCRl8osmRjh9TyawGCvypcIp5ErdOzV\n"
	os.WriteFile(knownHosts, []byte(a+key+b+key), 0o600)
	if found, err := ForgetHostKey(HostKeyAlias("node//a", "", 22), a); !found || err != nil {
		t.Errorf("%v, %v", found, err)
	}
	if left, _ := os.ReadFile(knownHosts); string(left) != b+key {
		t.Errorf("left %q", strings.TrimSpace(string(left)))
	}
}
