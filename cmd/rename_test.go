package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

// The real command in a subprocess, TestSSHProxyProcess runs it.
func TestRename(t *testing.T) {
	renamed := make(chan string, 1)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		send := func(s string) { ws.WriteMessage(websocket.TextMessage, []byte(s)) }
		send(`{"action":"serverinfo"}`)
		for {
			var req struct{ Action, NodeID, Name, ResponseID string }
			if ws.ReadJSON(&req) != nil {
				return
			}
			switch req.Action {
			case "authcookie":
				send(`{"action":"authcookie","cookie":"c","rcookie":"r"}`)
			case "meshes":
				send(`{"action":"meshes","meshes":[{"_id":"mesh//m","name":"Lab","mtype":2},{"_id":"mesh//s","name":"Synced","mtype":2,"flags":2},{"_id":"mesh//o","name":"Loose","mtype":2,"flags":18}]}`)
			case "nodes":
				send(`{"action":"nodes","nodes":{"mesh//m":[{"_id":"node//a","name":"a","pwr":1},{"_id":"node//ro","name":"ro","pwr":1}],
					"mesh//s":[{"_id":"node//s","name":"s","pwr":1}],"mesh//o":[{"_id":"node//o","name":"o","pwr":1}]}}`)
			case "changedevice":
				result := "ok"
				if req.NodeID == "node//ro" {
					result = "Access Denied"
				} else {
					renamed <- req.NodeID + " " + req.Name
				}
				send(`{"action":"changedevice","responseid":"` + req.ResponseID + `","result":"` + result + `"}`)
			}
		}
	}))
	t.Cleanup(server.Close)
	host := strings.TrimPrefix(server.URL, "https://")
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(configPath, []byte(`{"default_profile":"test","profiles":[{"name":"test","server":"`+host+`","username":"test-user"}]}`), 0600); err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		node, name, renamed, stdout, stderr string
	}{
		{"a", " Bench 2 ", "node//a Bench 2", "Renamed node//a to Bench 2\n", ""},
		{"o", "Bench 3", "node//o Bench 3", "Renamed node//o to Bench 3\n", "when the node reconnects"},
		{"ro", "x", "", "", "Manage Device Group Computers right"},
		{"s", "x", "", "", "the group Synced keeps names the same as hostnames"},
		{"a", " ", "", "", "1 to 64 characters"},
		{"a", strings.Repeat("é", 65), "", "", "1 to 64 characters"},
	} {
		process := exec.CommandContext(t.Context(), executable, "-test.run=^TestSSHProxyProcess$", "--", "rename", "-k", "-C", configPath, "-i", c.node, c.name)
		process.Env = append(os.Environ(), "MCC_TEST_SSH_PROXY=1", "MCC_TEST_SSH_SERVER="+host)
		var stdout, stderr bytes.Buffer
		process.Stdout, process.Stderr = &stdout, &stderr
		err := process.Run()
		if (err == nil) != (c.renamed != "") || stdout.String() != c.stdout || (stderr.Len() == 0) != (c.stderr == "") || !strings.Contains(stderr.String(), c.stderr) {
			t.Errorf("%s to %q: %v, stdout %q, stderr %q", c.node, c.name, err, &stdout, &stderr)
		}
		got := ""
		select {
		case got = <-renamed:
		default:
		}
		if got != c.renamed {
			t.Errorf("%s to %q renamed %q, want %q", c.node, c.name, got, c.renamed)
		}
	}
}
