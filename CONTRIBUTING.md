# Contributing to Konnect

Thanks for wanting to help. Konnect lets you control your Windows PC from your Android phone through a relay server, and it is open source, so bug reports, ideas, documentation fixes and code are all welcome. You don't need to be an expert in Go to help.

Please be kind and patient with everyone in the project. Assume good intent, give feedback on the work and not the person, and remember that most contributors are doing this in their spare time.

## Ways to contribute

- **Report a bug.** Something broke, or behaves differently from the README.
- **Suggest a feature.** Tell us what you want to do and why.
- **Improve the documentation.** Fix a confusing step, add a missing command, correct a typo.
- **Test on real devices.** Try the app on different phones, Windows versions and networks, and report what you find.
- **Write code.** Fix a bug or build a feature (see the ideas at the end).

## Before you start

1. **Look at the existing issues** to see whether someone has already reported or claimed the same thing.
2. **For anything bigger than a small fix, open an issue first** and describe what you plan to do. This avoids you spending hours on something that doesn't fit the project's direction, or that someone else is already building.
3. Small fixes, such as typos, clear bugs and README improvements, can go straight to a pull request.

## Reporting a bug

Open an issue and include as much of this as you can:

- What you did, step by step, and what you expected to happen.
- What actually happened, with the exact error text or a screenshot.
- Which part is affected: the **agent** (PC), the **phone app**, or the **relay server**.
- Your setup: Windows version, Android version and phone model, and where the server runs (your PC, Render, a VPS).
- For the agent, the last lines of its log: `Get-Content "$env:APPDATA\konnect\agent.log" -Tail 30`
- For the server, the relevant lines from its log.

**Remove anything private before posting.** Never paste a registration key, `KONNECT_SECRET`, a database connection string, a password, a token, or the contents of `agent.json`. Blur them out of screenshots too.

## Reporting a security problem

Please **don't open a public issue** for a security vulnerability, because that puts every user at risk before a fix exists. Email the maintainer privately at **[moenmburu41@gmail.com]** with the details and steps to reproduce, and allow reasonable time for a fix before sharing it publicly.

Keep in mind the project's known design limit: screen pictures and input pass through the relay without end-to-end encryption, so the person who runs a relay can technically see that traffic. This is documented in the README, and improvements to it are welcome.

## Setting up for development

You need:

- **Windows** for running the agent, because screen capture is Windows-specific.
- [Go](https://go.dev/dl/), the version listed in `go.mod`.
- For the phone app: JDK 17, the Android SDK (through Android Studio), `adb`, and an Android phone with USB debugging.
- Git.

Get the code:

```powershell
git clone https://github.com/Moen-nganga/Konnect.git
cd Konnect
go mod tidy
```

If `go mod tidy` fails with a network error, run it again. Downloads sometimes get cut off.

### Run everything locally

Open three PowerShell windows in the project folder:

```powershell
$env:KONNECT_SECRET = "a-long-random-string-of-at-least-32-characters"
go run ./cmd/server
```

```powershell
go run ./cmd/agent -server localhost:8080 -name dev-pc
```

```powershell
go run ./cmd/mobile
```

The agent asks you to choose a password the first time. In the last window you sign in with `dev-pc` and that password. If the app can't reach your server, open its menu, choose **Server**, and enter the address (for `go run ./cmd/mobile` on the same PC, `localhost:8080`).

To try the real phone app, build and install it by following **Building the phone app** in the [README](README.md).

### Where things live

| If you want to change... | Look in |
|---|---|
| What the phone sends and receives | `internal/protocol/` |
| Screen capture | `internal/agent/capture/` |
| Mouse and keyboard on the PC | `internal/agent/input/` |
| One phone session (pictures, input, keep-alives) | `internal/agent/session/` |
| The agent program (registering, startup, logging) | `cmd/agent/` |
| Sign-in, tokens, passwords | `internal/auth/`, `internal/server/server.go` |
| The relay that joins the two connections | `internal/server/signaling/` |
| The device database (SQLite and Postgres) | `internal/server/store/` |
| The phone app screens and menu | `internal/mobile/ui/` |
| Touch gestures (tap, scroll, pinch) | `internal/mobile/gestures/` |
| Phone sign-in and connection logic | `internal/mobile/client/` |
| The hidden agent setup script | `scripts/install-agent.ps1` |

## Making changes

1. **Fork** the repository and create a branch for your change, with a short descriptive name such as `fix-scroll-direction` or `add-change-password`.
2. Keep each pull request focused on **one** thing. Small pull requests get reviewed and merged faster.
3. Follow the existing style:
   - Format your code with `gofmt` (`gofmt -w .`) and run `go vet ./...`.
   - The codebase doesn't use code comments. Prefer clear names and small functions instead.
   - Keep the phone app's look consistent: colors and reusable controls live in `internal/mobile/ui/theme.go`.
4. **Don't commit secrets or build output.** Keep `.apk`, `.exe`, `.db`, `agent.json`, `.env` files and connection strings out of Git.
5. **Update the documentation** when you change behavior, flags, settings or setup steps. The README is the main guide, so it should stay correct.

### If you change the protocol

The phone, the agent and the server share the message formats in `internal/protocol/`. If you change how messages are sent in a way older builds can't understand, increase `Version` in `internal/protocol/messages.go`. Builds with different versions refuse to connect to each other, which is what you want. Remember that the agent and the phone app must then be rebuilt together, and say so in your pull request.

### If you change the database

`internal/server/store/` works with both SQLite and Postgres. Write queries with `?` placeholders (they are converted for Postgres), keep column types that both databases accept, and make schema changes in a way that upgrades an existing database without losing data.

### Adding support for another operating system

Screen capture for Windows is in `internal/agent/capture/capture_windows.go`. It provides three small functions (`displayCount`, `displayBounds` and `grab`). Supporting macOS or Linux means adding files such as `capture_darwin.go` or `capture_linux.go` with the same three functions. Other parts of the agent, such as the startup script, are Windows-specific today and would need equivalents.

## Testing your change

There is no automated test suite yet, so please test by hand and describe what you did in your pull request. Adding Go tests (`go test ./...`) is a very welcome contribution in itself, especially for the gesture recognizer, the protocol messages and the server's sign-in logic.

Before you open a pull request, check the parts your change could affect:

- It builds: `go build ./...` and `go vet ./...`
- **Server:** it starts, and `/healthz` returns `{"status":"ok"}`.
- **Agent:** it registers, stays connected, and the log ends with `connected to relay`.
- **Phone app:** sign in, see the screen, and try tap, scroll, drag, pinch, the keyboard and **End**.
- **Hidden agent:** if you touched the agent or the setup script, run the setup script and confirm the agent starts after you sign out and back in.
- Try a wrong password and a stopped agent, to make sure the error messages still make sense.

## Opening a pull request

In your pull request, explain:

- **What** you changed and **why**.
- **How you tested it**, including the devices and Windows and Android versions.
- **Screenshots or a short screen recording** for anything that changes the look of the app.
- Which issue it fixes, if any, for example `Fixes #12`.

Expect some back-and-forth. Reviewers may ask for changes, and that is normal. If you don't hear back within a couple of weeks, feel free to add a polite comment.

By contributing, you agree that your contribution is released under the project's license (see the `LICENSE` file).

## Ideas for first contributions

If you're looking for something to work on, these would be valuable:

**Good starting points**
- Improve the README and setup steps wherever you got stuck.
- Add Go tests for existing code.
- Add a **change password** option to the agent.
- Show which server the app is using, and warn when a saved sign-in belongs to a different one.
- A build option to set `DefaultServer` without editing the code.

**Bigger features**
- Encrypt the password saved in `agent.json` using Windows' built-in protection.
- A "remove this PC" action, so an owner can revoke a registered PC or signed-in phone.
- One-time invite codes or real user accounts, for running a shared server.
- A direct connection between phone and PC (WebRTC) for lower delay, with the relay as a fallback.
- Support for more than one monitor.
- Clipboard sharing, file transfer or sound.
- An agent for macOS or Linux, and a phone app for iOS.

Comment on an issue, or open one, before starting any of the bigger ones.

## Questions

If something isn't clear, open an issue and ask. Questions that help improve the documentation are welcome too.

Thank you for helping make Konnect better.