# MeshCentral Client guide

- [Desktop app](#desktop-app)
- [Command line](#command-line)
- [Port forwarding](#port-forwarding)
- [Device links](#device-links)
- [Sign-in and credentials](#sign-in-and-credentials)

## Desktop app

Every shell, file browser, desktop and details view is a tab; drag tabs to reorder them. The arrow on the device list's border, or Ctrl+Shift+B, folds the list away.

### Quick actions

Ctrl+K (Cmd+K on macOS, Ctrl+Shift+K inside a shell) searches every device, most used first. Enter opens a device; Tab lists its actions: shell, files, desktop, details, routes, run command, rename, notes and power.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="screenshots/dark-palette-actions.png">
  <img alt="Quick actions listing a device's shell, files, desktop, details, route presets and power actions" src="screenshots/light-palette-actions.png" width="640">
</picture>

### Device list

- **Open:** double-click a device or press Enter for a shell. Settings can change this to files, desktop, details or `ssh`.
- **Choose what shows** under each device's name in **Settings**, **Device list**. The hostname, IP address and OS show by default; the logged in users, description, tags and the web UI's other list columns can be added. Hover over a device to read a line that's cut off.
- **Rename** a device from its right-click menu or with F2. The new name shows for everyone on the server, the device keeps its hostname. It needs the Manage Device Group Computers right, and a group that doesn't sync names with hostnames.
- **Right-click** a device or group for notes, power actions and **Add agent**, which gives the same downloads, install commands and QR codes as the web UI, also for groups with no devices yet.
- **Sessions:** a device that someone has a desktop, shell, files or route session open on says so, live ("in use by bob, you"), whichever tool the session comes from. `mcc ls` has an "In use by" column. Search for `s:terminal` or `s:bob` to find these devices. A route counts only while a connection through it is open.
- **Details** shows what the web UI's General and Details tabs do, and each session's user, and updates as they change. Its power graph shows when the device was online, asleep or offline over the last 7 days; point at a bar for the exact times.

### Files

- Drop files on the list or on a folder to upload them.
- Drag onto a folder to move, with Ctrl to copy, or cut, copy and paste between Files tabs of the same device.
- Transfers run on their own channel, so browsing never waits for them.
- Double-click a text file to edit it. Saving keeps its owner and permissions, and warns if the file changed on the device in the meantime.

### Desktop

- **Clipboard** syncs text in both directions while the tab is active. It starts off in each tab.
- **Paste as keystrokes** types the clipboard on screens that refuse a paste.
- **Capture system keys** sends Alt+Tab, the Super key and other system shortcuts to the device.
- **Lock when closed** locks the device's screen when the desktop closes or the connection drops (Windows and Linux devices).
- **Fullscreen** (Ctrl+Alt+Enter) gives the desktop the whole screen. The toolbar hides after a moment; rest the pointer at the middle of the top edge to bring it back, or click its pin to keep it shown.
- **Separate window** moves the desktop out of its tab.
- **Window per display** opens each display of a Windows device in a window of its own. The desktop's tab or window keeps the toolbar and shows where the displays are.

To always open desktops in a separate window or with a window per display, set **Settings**, **Devices**, **Open desktops in**.

The toolbar also sets the display, the image quality, and fit or actual-size view.

### What each OS allows

Some agents can't do everything, and most ignore a request they don't know instead of refusing it. The app turns these off, and says why in the button's tooltip. `mcc` stops with the reason.

| Devices | Not available |
|---|---|
| iOS | Controlling the desktop (view only) and its clipboard, lock when closed, user consent, power actions and wake, run command, routes and SSH, editing, copying and moving files, new folders and renaming at the top level |
| Android | Lock when closed, Ctrl+Alt+Del, user consent, power actions and wake, run command, routes and SSH, editing, copying and moving files, new folders and renaming |
| macOS | Sleep, lock when closed, Ctrl+Alt+Del, a lower desktop resolution |
| Linux | Sleep, Ctrl+Alt+Del, a lower desktop resolution |

On iOS, the person holding the device has to start sharing its screen each time.

### Routes

Each port forward starts and stops on its own, and reopens on the same local port at the next connect. **Open** launches the matching client: the browser for web ports, `ssh` in a terminal, and `mstsc` or the system's `rdp://` handler for RDP. If the computer has no client for a route, a message says what to install, and the route keeps running for any other client. **Copy** gives the device's node ID, or an [SSH config](#ssh-config-and-vs-code-remote-ssh) block.

**Route presets**, in Settings, appear in **Add route** and in quick actions. A preset sets a name, remote port, protocol, optional target host and what to open:

- the browser, an SSH terminal, an SFTP client or an RDP client
- any URL scheme the OS handles, such as `sftp://`, `vnc://` or `smb://`
- a program with arguments, where `%L`, `%P` and `%N` are the local address, local port and device name
- nothing

### Devices without an agent

Devices in a "Local devices" group always show as online, since nothing reports their state. Double-click or **SSH** opens a terminal tab where the server logs in to the device, as the web UI's SSH does. It uses the login the server keeps for you, or asks for a user and a password or private key and can save it on the server. The device's menu offers **SSH with another login** and **Forget SSH login**. The server needs `"ssh": true` in its domain settings.

TCP routes to these devices work too, through the server or the group's relay device.

### Consent and recording

**User consent**, in the device's menu, toolbar and quick actions, asks the device's user before a desktop, shell or files session, even where the server doesn't require it. The desktop can also show a privacy bar, from which the user can end the session. This only adds to the server's consent policy.

While the user hasn't answered, the tab shows the agent's message. Tabs and routes are marked when the server records the session. The log (Ctrl+Shift+L) keeps a line for each session start, consent, recording and end, and for each dropped or restored server connection.

### Settings

Settings apply immediately and are kept per profile: theme, what the device list shows, double-click action, terminal scrollback, auto-connect on start and route presets.

The window shows the logo, title and icon the server's administrator set for the web UI (`titlePicture`, `title` and `pwaLogo` in `config.json`; the title and icon need MeshCentral 1.1.31 or later). Settings can turn this off.

## Command line

`mcc` is a single static binary, for scripts, SSH configs and headless machines. It covers everything except remote desktop, notes and editing files in place.

```bash
mcc search                                  # Find a device and print its node ID
mcc ls                                      # List online devices

mcc shell -i <nodeid>                       # bash on Linux/macOS, cmd on Windows
mcc shell -i <nodeid> --powershell
mcc shell -i <nodeid> --ask                 # The device's user allows access first

mcc ssh -i <nodeid>                         # SSH to the device; without an agent, the server's SSH with its saved login
mcc ssh user@192.0.2.10 -i <nodeid>         # SSH to a host the device can reach
mcc ssh -i <nodeid> --proxy                 # stdio mode for ProxyCommand
mcc ssh -i <nodeid> --new-host-key          # The device was reinstalled: forget its old SSH host key
mcc ssh admin -i <nodeid> --key ~/.ssh/id_ed25519 --save   # No agent: log in with this key, save it on the server

mcc route -L 8080:127.0.0.1:80 -i <nodeid>  # Forward local 8080 to port 80 on the device
mcc route -L 80                             # Pick the device interactively, random local port
mcc route -u -L 5353:192.0.2.1:53 -i <nodeid>  # UDP: local 5353 to DNS on a host the device reaches

mcc files ls  -i <nodeid> /var/log          # No path lists drives on Windows
mcc files get -i <nodeid> /etc/hosts .      # "-" as target writes to stdout
mcc files put -i <nodeid> a.txt b.txt /tmp  # "-" as source reads stdin
mcc files mkdir|rm [-r]|mv|cp -i <nodeid> ...
mcc files ls --ask -i <nodeid> /            # The device's user allows access first

mcc details -i <nodeid> [--json]
mcc rename -i <nodeid> "Bench 2"            # The name on the server, the hostname stays
mcc power wake|sleep|restart|off -i <nodeid>
mcc run -i <nodeid> "hostnamectl set-hostname edge-01"   # Fire and forget, no output
mcc run -i <nodeid> --as-user "notify-send hello"

mcc agent linux -g Lab                      # Install command for group Lab
mcc agent windows -g Lab --type background  # Download the agent; --arch, -o
mcc agent binary -g Lab --arch list         # Single binary agent, 15 platforms
mcc agent mobile -g Lab                     # QR code for the MeshAgent app
mcc agent macos -g Lab --link               # Print the download link instead

mcc profile add -n work -s mesh.example.com -u admin   # Asks for the password
mcc profile add -n sso  -s mesh.example.com --sso
mcc profile key work                        # Set the server's URL login key, --remove
mcc profile list | default <name> | rm <name>
mcc password                                # Protect the saved logins with an app password; --remove, --forget
mcc config                                  # Print the config file location
```

Omit `-i` to pick the device interactively; the same applies to `-g` and remote paths. Node IDs work with or without the `node//` prefix. Wrap them in single quotes when they contain `$`.

Every command takes `-P` for another profile, `-C` for another config file and `-t` for a 2FA token. Commands that work on a device or group also take `-k` to skip TLS verification (testing only) and `--debug`.

`mcc ssh` and the app's SSH routes remember each device's SSH host key in `~/.ssh/known_hosts`, under the device's ID, and refuse to connect if it changes later. `mcc ssh` accepts the key of a new device without asking, the app asks. After reinstalling a device, run `mcc ssh` once with `--new-host-key`, or use **Forget SSH host key** in the app: right-click the device, or the route for a host behind it.

### SSH config and VS Code Remote-SSH

```
Host edge-01
  User root
  ProxyCommand mcc ssh -i 'node//abc$def...' --proxy
```

Use single quotes; OpenSSH runs `ProxyCommand` through `sh -c`. Launchers that skip the shell pass the quotes through, and `mcc` strips them. The desktop app's **Copy** button produces this block.

## Port forwarding

`mcc route -L` takes any of these forms:

```
[bind_address:]localport:target:remoteport
localport:remoteport
target:remoteport
remoteport
```

`bind_address` defaults to `127.0.0.1` (use `0.0.0.0` or `[::]` for all interfaces). `localport` is random when omitted. `target` defaults to the device itself and can be any host the device reaches. Put IPv6 addresses in brackets and quote the whole specification: `mcc route -L '8080:[2001:db8::10]:80'`. Scoped addresses such as `[fe80::1%eth0]` work on both ends.

### UDP routes

`-u` (or **Protocol: UDP** in the app) forwards datagrams instead of connections. Each local client address gets its own tunnel, closed after a minute without traffic either way. The MeshCentral agent sends UDP from an IPv4 socket, so IPv6 targets are refused. Replies must come from the port the datagrams went to: DNS, NTP, SNMP, syslog and most request and reply traffic work, protocols that move to another port (TFTP transfers, SIP media) don't.

In the app, a UDP route opens a client only through a preset or a device link.

## Device links

The web UI links a device's ports to MeshCentral Router with `mcrouter://` links. Once the desktop app is registered for them (**Settings**, **System integration**, **Open with this app**), it opens them instead, with any profile for that server. Routes opened by a link aren't reopened at the next connect. A link uses your login to the server, so the app asks before opening something new; it doesn't ask again for what's in Recent, or for the links an administrator set up.

An administrator can add links in the domain settings of the server's `config.json`, for all devices or by tag, device group or device:

```json
"deviceMeshRouterLinks": {
  "extralinks": [
    { "name": "Web admin", "protocol": "https", "port": 8443, "filter": ["tag:webserver"] },
    { "name": "NAS", "protocol": "http", "port": 80, "ip": "192.0.2.10", "localport": 8080, "filter": ["mesh//<group id>"] }
  ]
}
```

The app lists them in the device's **Open** menu, quick actions and **Add route**, on Linux too, where the web UI shows no such links.

| `protocol` | Opens |
|---|---|
| `http`, `https` | Browser |
| `ssh` | `ssh` in a terminal |
| `scp` | The system's app for `sftp://` links on Linux and Windows, else `sftp` in a terminal |
| `rdp` | RDP client |
| `mcrdesktop`, `mcrfiles` | The app's Desktop or Files tab |
| `vnc`, `ftp`, `telnet`, `smb` | The system's app for these links |
| `custom` | The route preset for that port, if any |
| Any other name | The route preset with that name |

SSH, RDP, VNC and HTTP(S) use the alternate port set on the device in the web UI, if any. So does `mcc ssh`.

## Sign-in and credentials

Profiles store the server URL and username in `~/.config/mcc/meshcentral-client.json`. Passwords, 2FA cookies, SSO tokens and login keys go to the OS keyring: Secret Service on Linux, Keychain on macOS, Credential Manager on Windows. The desktop app and CLI share both.

### App password

The keyring opens with your system login, so anyone using your unlocked session can connect with the saved logins. An app password, off by default, protects them: **Settings**, **Security** in the app, or `mcc password`. It encrypts the saved logins in the keyring with AES-256, under a key made from the password with Argon2id. The app asks for it once, when it opens, and `mcc` each time it logs in.

- `mcc` asks on the terminal, also as a `ProxyCommand`. Without a terminal, as in cron jobs and some editors' SSH connections, it can't ask and the login fails.
- Any password works, but guessing it is the only practical way in, so the app and `mcc` rate its strength. Four or more random words are strong and easy to remember. Avoid names, dates, keyboard patterns and passwords you use elsewhere.
- The password can't be recovered. **Forgot password** in the app, or `mcc password --forget`, deletes the saved logins and keeps the profiles; then enter their passwords again by editing them in the app, or with `mcc profile rm` and `add`.
- Update the app and `mcc` together before setting one, older versions can't read the encrypted logins and send them to the server as they are, a failed login.
- Setting or changing it doesn't reach copies made earlier, such as backups of the keyring. If one may have leaked, change the server passwords too.
- Profile names, servers and usernames aren't encrypted.
- Someone who can delete keyring entries can delete all of them, and the app then looks like one that never had a password. If it asks for logins you had saved, check **Settings**, **Security** before entering them.
- The app stays unlocked until you quit it.
- It doesn't protect against malware running as your user while the app is unlocked.

A saved password only goes to the server and user it was saved for: changing either in a profile asks for the password again. **Skip TLS verify** applies to the picked profile and is off again for the next.

### Two-factor authentication

`mcc` prompts for the token, or takes it with `--token`. Type `email` or `sms` at the prompt to have the server send one. After a successful login, the server's "remember this device" cookie is kept in the keyring, so later logins and reconnects skip the token until it expires (30 days by default).

### URL login key

Servers with `loginKey` in their domain settings only answer when the address ends in `?key=<key>`. Set the key in the profile: **Login key** in the app, `--login-key` with `mcc profile add`, or `mcc profile key` for an existing one. The CLI asks for the key, or reads it from a pipe, so it stays out of the shell history. A Router link from a web UI opened with the key brings it along. The Linux install command and single binary agent links contain the key, the server refuses them without it. The key is shared by everyone on the domain and, being part of the address, can end up in browser history and proxy logs, so it doesn't replace strong passwords and 2FA.

### Single sign-on

For accounts that sign in through OIDC, SAML, Azure, Google or any other web UI method, create the profile with `--sso`, or tick **Log in with single sign-on** in the app. MeshCentral completes these sign-ins only in a browser, so the client takes over the browser session through the web UI's **Launch MeshCentral Router** link and exchanges it for a 30-day login token. No password is stored.

1. Sign in to the web UI, click **Router** below the device list.
2. Copy the **Launch MeshCentral Router** link (`mcrouter://...`) and paste it at the CLI prompt or into the app's dialog. The link is valid for an hour, from the same IP address only.
3. In the desktop app, **Open Router links with this app** registers `mcrouter://` once, so later sign-ins take a single click. The same is in **Settings**, **System integration**, which also undoes it on Linux and Windows. The Windows installer, the macOS app and integrated AppImages register it themselves; on macOS the button takes the links over when another app has them. After moving a portable copy (the Windows `.zip` or an AppImage run on its own), register it again.

On Linux, the web UI hides the Router button. Open the browser's developer console on the MeshCentral page and run `p10showMeshRouterDialog()` to get the same dialog.

The button is also hidden for accounts with the **No Tools (MeshCmd/Router)** right, and MeshCentral refuses the client for them, with or without single sign-on. An administrator can untick it in the account's permissions. Accounts get it at creation when `newAccountsRights` contains `notools`, so removing it there only changes new accounts.
