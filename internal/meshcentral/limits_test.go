package meshcentral

import "testing"

// What each OS's agent lacks, all of it: what isn't listed has to stay on.
func TestDeviceLacks(t *testing.T) {
	phone := []Feature{FeatConsent, FeatWake, FeatPower, FeatSleep, FeatRun, FeatRoute, FeatEdit, FeatCtrlAltDel, FeatLock}
	for os, want := range map[string][]Feature{
		"":        nil,
		"Windows": nil,
		"Linux":   {FeatCtrlAltDel, FeatScaling, FeatSleep},
		"FreeBSD": {FeatCtrlAltDel, FeatScaling, FeatLock, FeatSleep},
		"macOS":   {FeatCtrlAltDel, FeatScaling, FeatLock, FeatSleep},
		"Android": append([]Feature{FeatFolders}, phone...),
		"iOS":     append([]Feature{FeatControl, FeatClipboard}, phone...),
	} {
		lacks := map[Feature]bool{}
		for _, f := range want {
			lacks[f] = true
		}
		d := Device{BaseOS: os, Agent: true}
		for f := FeatControl; f <= FeatFolders; f++ {
			if why := d.Lacks(f); (why != "") != lacks[f] {
				t.Errorf("%q, feature %d: %q, want lacking %v", os, f, why, lacks[f])
			}
			d.Local = true
			if why := d.Lacks(f); why != "" {
				t.Errorf("%q without an agent, feature %d: %q", os, f, why)
			}
			d.Local = false
		}
	}
	for _, c := range []struct {
		os, dir string
		lacks   bool
	}{{"iOS", "/", true}, {"iOS", "", true}, {"iOS", "/Docs", false}, {"Android", "/Images", true}, {"Linux", "/", false}} {
		if why := (Device{BaseOS: c.os}).LacksIn(c.dir); (why != "") != c.lacks {
			t.Errorf("folders in %q on %s: %q, want lacking %v", c.dir, c.os, why, c.lacks)
		}
	}
}
