package meshcentral

// Feature is something the app offers that only some agents do, which
// their capabilities (Cap*) don't tell.
type Feature int

const (
	FeatControl    Feature = iota + 1 // the mouse and keyboard in the desktop
	FeatClipboard                     // the desktop's clipboard sync
	FeatCtrlAltDel                    // Desktop.CtrlAltDel
	FeatLock                          // locking the screen when the desktop closes
	FeatScaling                       // Desktop.SetScaling
	FeatConsent                       // asking the device's user first, or a privacy bar
	FeatWake
	FeatPower // restart and power off
	FeatSleep
	FeatRun     // RunCommand
	FeatRoute   // routes, SSH through one too
	FeatEdit    // writing files in place, moving and copying them
	FeatFolders // new folders and renaming, see LacksIn
)

// Lacks says why d's agent can't do f, "" where it can. It goes by the OS of
// the agent's type, as the web UI does, and by what the agents' sources
// ignore: they don't report it, and most don't answer either. An unknown OS
// lacks nothing.
func (d Device) Lacks(f Feature) string {
	if d.Local {
		return "" // no agent, what it offers doesn't depend on its OS
	}
	os := d.BaseOS
	phone := os == "iOS" || os == "Android"
	switch f {
	case FeatControl:
		if os == "iOS" {
			return "iOS lets no app control the device"
		}
	case FeatClipboard:
		if os == "iOS" {
			return "the iOS agent doesn't share the clipboard"
		}
	case FeatCtrlAltDel:
		if os != "" && os != "Windows" {
			return "only Windows devices take it"
		}
	case FeatLock:
		if os != "" && os != "Windows" && os != "Linux" {
			return "only Windows and Linux devices do it"
		}
	case FeatScaling:
		if os != "" && os != "Windows" && !phone {
			return "only Windows and Android devices do it"
		}
	case FeatSleep:
		if os != "" && os != "Windows" && !phone {
			return "the " + os + " agent can only restart and power off"
		}
		fallthrough
	case FeatConsent, FeatWake, FeatPower, FeatRun, FeatRoute, FeatEdit:
		if phone {
			return os + " devices don't offer it"
		}
	case FeatFolders:
		if os == "Android" {
			return "Android devices don't offer it"
		}
	}
	return ""
}

// LacksIn is Lacks for FeatFolders in the folder dir: iOS has the folders
// the agent was given at the top, which stay as they are.
func (d Device) LacksIn(dir string) string {
	if !d.Local && d.BaseOS == "iOS" && (dir == "" || dir == "/") {
		return "iOS devices only do it inside a folder"
	}
	return d.Lacks(FeatFolders)
}
