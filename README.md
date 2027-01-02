# Konnect

Control your Windows PC from your Android phone, from anywhere. Your phone shows your PC screen, and you control it by touch, like using an iPad: tap to click, drag to scroll, pinch to zoom.

Konnect has three parts, all written in Go:

| Part | Where it runs | What it does |
|---|---|---|
| **Agent** | Your Windows PC | Captures the screen, and performs the taps and key presses it receives |
| **Phone app** | Your Android phone | Shows the PC screen and turns touches into commands |
| **Relay server** | A server both devices can reach (Render, a VPS, or your own PC) | Checks your password and connects your devices |

## How it works

The PC and the phone never connect to each other directly. Both connect **outward** to the relay server, which joins the two connections. Because of that, no router settings or port forwarding are needed, and the devices can be on different networks.

1. The agent registers with the relay once, using a **PC name** and a **password** that you choose.
2. In the phone app you sign in with the same PC name and password. The relay checks them and gives the phone a signed token, so later connections need no password.
3. The agent stays connected to the relay, waiting.
4. When you open the app, the relay tells the agent a phone is calling, and the two connections are joined.
5. Screen pictures flow to the phone, and your taps, scrolls and keys flow back.

The relay's database stores only the registered devices and a salted hash of each PC's password, never the password itself. Screen pictures and input pass through memory and are not saved.

## Requirements

- A **Windows PC** (the agent captures the screen with Windows-specific code)
- An **Android phone**
- [Go](https://go.dev/dl/) (the version in `go.mod`)
- A relay server both devices can reach. For a quick test, your own PC on the same Wi-Fi works.
- To build the phone app: JDK 17, the Android SDK (via Android Studio), and `adb`

## Quick start (Running the server locally on the same WIFI network)

Open three PowerShell windows in the project folder.

**1. Start the relay server**

```powershell
$env:KONNECT_SECRET = "a-long-random-string-of-at-least-32-characters"
go run ./cmd/server
```

**2. Start the agent**

```powershell
go run ./cmd/agent -server localhost:8080 -name my-pc
```

The first time, it asks you to choose a password for the PC (at least 8 characters) and register it under the PC name, which defaults to your computer name. You can pick another name with `-name`.

**3. Open the phone app**

Install the app on your phone (see [Building the phone app](#building-the-phone-app)). In it, enter the PC name and the password, and tap **Sign in**. By default the app connects to the address in `DefaultServer` in `internal/mobile/client/client.go`. To use a different server, including one on your home network such as `192.168.1.10:8080`, open the menu (three lines, top left), choose **Server**, enter the address and tap **Save**. No rebuild is needed.

You can also try the app on your PC without a phone: `go run ./cmd/mobile`.

## Using the app

| Gesture | What it does |
|---|---|
| Tap | Click where you touched |
| Two quick taps | Double-click |
| One-finger drag | Scroll |
| Press and hold, then let go | Right-click |
| Press and hold, then drag | Drag and drop (move windows, select text) |
| Two-finger tap | Right-click |
| Pinch | Zoom the view on your phone (1x to 6x) |
| Two fingers moving together | Pan around while zoomed in |

**Toolbar**
- **Keyboard** opens a bar with a typing line, **Esc**, **Tab**, and **Ctrl / Alt / Win** checkboxes. Tick a box, then type a letter for a shortcut such as Ctrl+C. Tap **Done** to close it.
- **End** ends the session and returns to the connect screen.

Zooming only changes what you see on the phone. It doesn't change the PC screen.

## Deploying the relay to the internet

To control your PC when the phone is on another network, put the relay on a machine with a public address. Always use `https`, or your screen and sign-in token travel unencrypted.

### Option A: Render

1. Push the project to GitHub. Add `*.apk`, `*.exe` and `*.db` to `.gitignore`.
2. On [Render](https://render.com), create a **Web Service** from your repository.
3. Settings:
   - Runtime: **Go**
   - Build command: `go build -o konnect-server ./cmd/server`
   - Start command: `./konnect-server`
   - Health check path: `/healthz`
4. Add these environment variables:

   | Name | Value |
   |---|---|
   | `KONNECT_SECRET` | a long random string, at least 32 characters |
   | `KONNECT_REGISTRATION_KEY` | another secret only you know (recommended) |
   | `KONNECT_TRUST_PROXY` | `true` |
   | `KONNECT_DATABASE_URL` | a Postgres connection string, for example from Neon (recommended, see the note below) |

5. Open `https://your-service.onrender.com/healthz`. You should see `{"status":"ok"}`.

> **Free tier note:** Render's free tier wipes the server's files on every restart, so a SQLite database stored on it is forgotten. The agent notices and registers again by itself, using the password it saved on your PC, so you only need to sign in on the phone again with the same PC name and password. To keep registrations across restarts, set `KONNECT_DATABASE_URL` to a hosted Postgres database such as Neon, or use a paid instance with a disk (set `KONNECT_DB` to a path on the disk, for example `/var/data/konnect.db`), or a small VPS.

### Option B: Your own VPS

```powershell
$env:GOOS = "linux"; $env:GOARCH = "amd64"
go build -o konnect-server ./cmd/server
Remove-Item Env:GOOS; Remove-Item Env:GOARCH
```

Copy `konnect-server` to the server and run it with the environment variables below. Put a reverse proxy such as Caddy in front of it for automatic HTTPS, and set `KONNECT_TRUST_PROXY=true`. Or give the server your own certificate with `KONNECT_TLS_CERT` and `KONNECT_TLS_KEY`.

### Server settings

| Variable | Required | Default | Meaning |
|---|---|---|---|
| `KONNECT_SECRET` | Yes | none | Signing key for tokens, at least 32 characters. Changing it signs out every device. |
| `KONNECT_ADDR` | No | `:8080` | Address to listen on |
| `KONNECT_DB` | No | `konnect.db` | Path to the SQLite database |
| `KONNECT_DATABASE_URL` | No | none | Postgres connection string, for example from Neon. If set, it is used instead of `KONNECT_DB`, and registered PCs survive restarts. |
| `KONNECT_REGISTRATION_KEY` | No | none | If set, agents must supply it to register |
| `KONNECT_TRUST_PROXY` | No | `false` | Set to `true` behind a reverse proxy so rate limits see real client addresses |
| `KONNECT_TLS_CERT`, `KONNECT_TLS_KEY` | No | none | Certificate and key files for direct HTTPS |

## Running the agent

```powershell
go run ./cmd/agent -server https://your-service.onrender.com -registration-key YOUR_KEY -name my-pc
```

| Flag | Meaning |
|---|---|
| `-server` | Relay address. Also read from `KONNECT_SERVER`. Default `localhost:8080`. |
| `-registration-key` | Registration key, if the server requires one. Also read from `KONNECT_REGISTRATION_KEY`. |
| `-name` | The PC name you sign in with on the phone. Defaults to the name saved in `agent.json`, or else your computer name. Use 3 to 32 characters: letters, numbers, dots, dashes and underscores. |
| `-credentials` | Where the agent saves its login. Default `%AppData%\konnect\agent.json`. |
| `-password` | Password for this PC. Also read from `KONNECT_PASSWORD`. If left out, the agent asks for it on the first run. |
| `-logfile` | Write messages to this file instead of the console. Use this when the agent runs hidden. |
| `-register-only` | Register this PC with the server and exit, without starting the agent. |

The agent saves its login in `agent.json`, including the password, so it can register again by itself if the server forgets it. Keep that file private. The agent reconnects on its own if the connection drops.

## Setting up a hidden agent

A hidden agent runs in the background with no window, starts by itself every time you sign in to Windows, and keeps your PC reachable from the phone. It works the same way on any server, so every person who uses Konnect sets up their own on their own PC.

**What it needs**
- The PC must be **on, signed in, awake and not locked**. The agent starts when you sign in, not when the PC powers on. A normal Windows service can't capture the screen, so the agent runs inside your own signed-in session. On the lock screen the phone shows a blank screen.
- Set Sleep to Never while the PC is plugged in (Settings, System, Power).
- A relay server that is running, its address, and its registration key if it has one.
- Either Go and this project's source (the script builds the agent for you), or a ready-built `konnect-agent.exe`.

No administrator rights are needed.

### Option 1: Setup script (recommended)

From the project folder, run:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\install-agent.ps1
```

The script asks for three things:
1. **Server address**, for example `https://my-server.onrender.com`.
2. **PC name**, which you will type on the phone. It suggests your computer name.
3. **Registration key**, or just press Enter if your server has none.

Then it:
1. builds the agent into `C:\Konnect\konnect-agent.exe`
2. registers the PC and asks you to **choose a password** (8 to 72 characters, typed twice, nothing shows as you type)
3. creates a small hidden launcher and a startup entry
4. starts the agent and waits until it reports that it has connected to the relay

When it prints `Done`, sign in on the phone with the PC name and password. You can also pass the answers on the command line:

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\install-agent.ps1 -Server https://my-server.onrender.com -Name my-pc -RegistrationKey YOUR_KEY
```

| Option | Meaning |
|---|---|
| `-Server` | Relay server address |
| `-Name` | PC name to sign in with |
| `-RegistrationKey` | Registration key. Use `-RegistrationKey ""` if the server has none. |
| `-InstallDir` | Where to put the agent and launcher. Default `C:\Konnect`. |
| `-AgentExe` | Path to a ready-built `konnect-agent.exe`, used instead of building from source |
| `-Uninstall` | Stop the hidden agent and remove it from startup |

Running the script again is safe. It stops the old agent, rebuilds, keeps your saved login and starts a fresh one. Run it again whenever you change the server address or the registration key.

### Option 2: Manual steps

Run these once, in PowerShell, from the project folder.

1. Stop any running copy and build the agent into a permanent folder:

   ```powershell
   Stop-Process -Name konnect-agent -ErrorAction SilentlyContinue
   mkdir C:\Konnect -Force
   go build -o C:\Konnect\konnect-agent.exe ./cmd/agent
   ```

2. Register the PC. It asks you to choose a password, then exits:

   ```powershell
   C:\Konnect\konnect-agent.exe -server https://your-service.onrender.com -registration-key YOUR_KEY -name my-pc -register-only
   ```

3. Create the launcher that starts the agent hidden, with its messages going to a log file. Edit the server address, key and name in the second line. If your server has no registration key, delete ` -registration-key YOUR_KEY` from that line.

   ```powershell
   $log = "$env:APPDATA\konnect\agent.log"
   $line = 'CreateObject("Wscript.Shell").Run """C:\Konnect\konnect-agent.exe"" -server https://your-service.onrender.com -registration-key YOUR_KEY -name my-pc -logfile ""' + $log + '""", 0, False'
   Set-Content -Path C:\Konnect\start-agent.vbs -Value $line -Encoding ASCII
   ```

4. Make Windows run the launcher at every sign-in:

   ```powershell
   Set-ItemProperty -Path "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run" -Name "KonnectAgent" -Value 'wscript.exe "C:\Konnect\start-agent.vbs"'
   ```

5. Start it now and check:

   ```powershell
   wscript.exe C:\Konnect\start-agent.vbs
   ```

### Check that it works

Wait about ten seconds, then run:

```powershell
Get-Process konnect-agent
Get-Content "$env:APPDATA\konnect\agent.log" -Tail 10
```

You should see a process listed, and **new log lines dated today** ending with `connected to relay, waiting for your phone`. Old lines from earlier days don't count. Then sign out and back in to Windows and run the same two commands, to prove it starts by itself.

### Managing the hidden agent

| Task | Command |
|---|---|
| See whether it is running | `Get-Process konnect-agent` |
| Read its log | `Get-Content "$env:APPDATA\konnect\agent.log" -Tail 20` |
| Stop it | `Stop-Process -Name konnect-agent` |
| Start it again | `wscript.exe C:\Konnect\start-agent.vbs` |
| Update the agent after changing the code | Stop it, rebuild with `go build -o C:\Konnect\konnect-agent.exe ./cmd/agent`, then start it again |
| Change the server address or registration key | Run the setup script again, or recreate the launcher (manual step 3) |
| Remove it completely | `powershell -ExecutionPolicy Bypass -File .\scripts\install-agent.ps1 -Uninstall` |

To remove it by hand: stop it, then `Remove-ItemProperty -Path "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run" -Name "KonnectAgent"`.

Windows won't let you rebuild the agent while it is running, so always stop it before building.

To change the password, register the PC again under a new name (`-name`) and sign in on the phone with that name.

### If the hidden agent doesn't start

A hidden agent can't show errors on screen, so run it in a visible window to see the problem:

```powershell
Stop-Process -Name konnect-agent -ErrorAction SilentlyContinue
C:\Konnect\konnect-agent.exe -server https://your-service.onrender.com -registration-key YOUR_KEY -name my-pc
```

Whatever it prints is the cause:

| Message | Meaning and fix |
|---|---|
| `connected to relay, waiting for your phone` | The agent is fine. The problem is the launcher or the startup entry, so run the setup script again. |
| `invalid registration key` | The key doesn't match the server's `KONNECT_REGISTRATION_KEY`. Fix it and recreate the launcher. |
| `that PC name is already taken, or the password is wrong` | The server already has this name with another password. Choose a new name. |
| `no password is set for this PC` | The saved login is missing. Delete `%AppData%\konnect\agent.json` and register again. |
| `another Konnect agent is already running` | A copy is already running. Stop it first. |
| `could not reach the server` | Check the address and your internet connection. |

The log file is only written by the hidden agent. If its newest line is from an old date, the agent hasn't run since then.

## Building the phone app

Install the packaging tool once:

```powershell
go install gioui.org/cmd/gogio@latest
```

Then, from the `cmd\mobile` folder, with your phone connected by USB and USB debugging on:

```powershell
& "$(go env GOPATH)\bin\gogio.exe" -target android -appid com.moen.konnect -name Konnect -icon ..\..\assets\icon.png -o konnect.apk .
adb install -r konnect.apk
```

If installing fails with `INSTALL_FAILED_UPDATE_INCOMPATIBLE`, an older copy signed with a different key is on the phone. Remove it and install again:

```powershell
adb uninstall com.moen.konnect
adb install konnect.apk
```

`gogio` needs JDK 17 and the Android SDK. Set the `ANDROID_HOME` environment variable to the SDK folder, normally `%LOCALAPPDATA%\Android\Sdk`.

## Troubleshooting

| Problem | What to try |
|---|---|
| "Wrong PC name or password" | Check the PC name (not case sensitive) and the password. The server gives this same message when the PC isn't registered there, so also make sure the agent is running and its log ends with a line from today saying `connected to relay`. After 10 wrong attempts for the same name, sign-in is paused for 5 minutes. |
| "Your sign-in has expired" | The server forgot this phone, or the token ran out. Sign in again with your PC name and password. |
| "Your PC is offline" | The agent isn't running or can't reach the server. See [If the hidden agent doesn't start](#if-the-hidden-agent-doesnt-start). |
| Server exits with "signing secret is too short" | Set `KONNECT_SECRET` to at least 32 characters. |
| Phone shows a blank or frozen screen | The PC is locked or asleep, or the agent was stopped. |
| Scrolling feels backwards | Set `NaturalScroll: true` in the `input.Config` passed in `cmd/agent/main.go`. |
| Lag when typing or scrolling | Move closer to the router, or use the 5 GHz band. The agent already limits how many pictures are in flight, so lag from a weak connection stays small. |
| The first connection is slow | Free hosting may be waking up. Wait a minute and retry. |
| Sign-in fails right after changing servers | Check the `Server:` line on the sign-in screen. It must match the server your agent uses. |

## Project layout

```
cmd/
  agent/       PC agent: registers with a name and password, serves sessions
  mobile/      Phone app entry point
  server/      Relay server entry point
scripts/
  install-agent.ps1   One-step setup for a hidden agent
internal/
  agent/
    capture/   Screen capture, resizing and JPEG encoding
    input/     Mouse and keyboard actions on the PC
    session/   Runs one phone session: pictures, input, heartbeats
  auth/        Tokens and password helpers
  mobile/
    client/    Sign-in, connecting, saved login and server setting
    gestures/  Touch recognizer: taps, scrolls, drags, pinch
    ui/        Connect screen, menu, remote screen, keyboard
  protocol/    The messages the devices exchange
  server/
    pairing/   Rate limiting
    signaling/ Tracks online agents and joins connections
    store/     Database of registered devices (SQLite or Postgres)
  transport/   WebSocket connection used by everything
```

The protocol version is `Version` in `internal/protocol/messages.go`. Rebuild the agent and the phone app together whenever it changes, because a different version is refused.

## Security notes

- Always use `https` for a server on the internet.
- Keep `KONNECT_SECRET`, `KONNECT_REGISTRATION_KEY` and your database connection string private and out of Git.
- The agent's saved login (`agent.json`) contains the PC's password and a token, and the hidden launcher (`start-agent.vbs`) contains the registration key. Keep both files on your own PC and never share them.
- Sign-in attempts are rate limited per address and per PC name, and passwords are stored only as salted hashes.
- Screen pictures and input are not end-to-end encrypted. They pass through the relay in readable form, so only use a relay you control.

## Limitations

- The agent works on Windows only.
- It controls the main display only.
- There is no sound, clipboard sharing or file transfer.
- The PC has to be on, signed in, awake and unlocked.
- Everything goes through the relay, so there is some extra delay compared with a direct connection.