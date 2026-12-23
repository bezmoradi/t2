# CLAUDE.md

Guidance for Claude Code in this repository. User-facing setup and behaviour are in README.md and `docs/` (install, usage, development); this file covers what the code doesn't make obvious.

T2 (Talk to Text) is a Go CLI daemon: hold Ctrl+Shift to record, release to have AssemblyAI's streaming API transcribe it, and the text is pasted into the focused app. It runs on macOS (cgo) and Linux (no cgo).

## Commands

```bash
go build -o t2 ./cmd/t2          # build
go run -race ./cmd/t2 -v         # run from source; -v prints timings, chunks, billed seconds
go install github.com/bezmoradi/t2/cmd/t2@main
scripts/release.sh 1.3.1 /tmp/t2-dist   # local release, clean checkout on macOS: four archives, install.sh, SHA256SUMS

# Checks to run before any commit: every platform must vet and build
go vet ./... && GOOS=linux CGO_ENABLED=0 go vet ./... && GOOS=windows go vet ./...
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build ./... && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build ./...
```

Running the real binary creates `~/.config/t2` (mode 0700) and its lock file, and exits if another t2 holds the lock. The folder comes from the user database (`os/user`), not `$HOME`, so a temporary `HOME` doesn't isolate a run: it still takes the real lock, and a failed dictation replaces the user's saved recording. Run experiments in a container, or as another user, with `ASSEMBLYAI_API_KEY=dummy`.

## Testing

The project has no Go tests; don't add them. Verify a change by vetting and building every platform, then by running the real binary. The end-to-end suite in `proctor/` runs t2 on Linux in a Docker container through Proctor, and CI runs it on every pull request and every push to main; `.claude/rules/proctor.md` says how to run it and what it can't check.

Linux can be run end to end in Docker (`golang:1.27-bookworm`):

- **Microphone:** a PulseAudio null sink, with its monitor as the default source and speech played into it with `paplay --latency-msec=20`. A null sink runs in 2 s blocks unless some stream asks for low latency, which delays the first audio by up to 2 s. Keep `pacat --latency-msec=20 -d <sink> < /dev/zero` running. PulseAudio run under `su` needs `XDG_RUNTIME_DIR` set, as a login session would.
- **X11 keys:** Xvfb plus `xdotool keydown`/`keyup`. t2 polls every 100 ms, and `xdotool key` taps for about 12 ms, so it's usually missed. Hold other keys for 150 ms, as a person does.
- **The /dev/input path:** a uinput virtual keyboard in a `--privileged` container with `-v /dev/input:/dev/input`, and `WAYLAND_DISPLAY` set so t2 takes that path. The Debian image has no `input` group; create it.
- **The API key:** use a dummy key. The dial then fails authentication and nothing is billed.
- **Paste:** check the text in a real app, not the tool's exit status, and include a GTK3 app (a `python3-gi` `Gtk.Entry` that prints its text works): GTK3 ignores shortcuts from wtype while GTK4 takes them. A headless Sway runs in Docker (`WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1 WLR_RENDERER=pixman sway`, as a non-root user). The container has no `LANG`, which is what exposed wtype's locale bug.

## Constraints

- **No comments in the code, ever.** That covers Go, C, the shell scripts and the workflow files: no doc comments, no inline comments, no commented-out code, and no version comment after a pinned action's SHA. A comment drifts from the code it describes, so the code is the only source of truth. Make names, named constants, types and small functions say what a comment would have said. The only exceptions are directives the toolchain reads: `//go:build`, `//export`, the `#cgo` and `#include` lines of a cgo preamble, a script's `#!` line and `# shellcheck` directives. C code goes in `.c` and `.h` files (`aq_darwin.c`, `keys_darwin.c`), never in the preamble. A constraint the code can't express goes in this file, not in a comment.
- **AssemblyAI bills the wall-clock time a session is open, idle included.** Never open a session outside a recording. The dial waits until a hold reaches 400 ms (`quickPressThreshold`), so taps and quick shortcuts never connect. Capture starts on the press and is buffered meanwhile. Every skip path closes a session that was opened. `speechModel` is pinned because the server default costs three times as much.
- **The API key** comes from `ASSEMBLYAI_API_KEY`, then `~/.config/t2/config.json` (0600, in a 0700 directory), then a hidden prompt that saves it. No `.env` file is read: one read from the working directory once billed another project's account. Never print or log the key; `--show-config` masks it, because people paste that output when asking for help.
- **Text from the server** (transcripts, error messages, close reasons) goes through `transcription.Sanitize` (or the daemon's `errText`) before it's printed or pasted, because it can contain terminal control characters. Server messages are capped at 1 MiB, and so is the update check's response. The update check prints a tag only once it parses as `vMAJOR.MINOR.PATCH`.
- **The paste keystroke, or the typing on Wayland, is sent once and never retried.** osascript and the Linux tools can report a failure after the keys were delivered, and a second paste corrupts what the user is typing. The text stays on the clipboard either way.
- **No cgo on Linux.** `go install` there must work with no C compiler and no `-dev` packages, and the release's linux archives are built with `CGO_ENABLED=0`. That's why the X11 poller uses `github.com/jezek/xgb` instead of Xlib, and why capture and beeps run `parecord` and `pacat`.
- **GitHub text:** `.github/workflows/claude.yml` reacts to mentions of the bot. Put handles in backticks in issues, PRs and comments.
- **Toolchain:** go.mod requires go 1.27.3, for the patched crypto/tls and crypto/x509. It pins `godebug x509sslcertoverrideplatform=0` so certificate checks stay on Apple's verifier.

## Platform split

Files are split by build constraint. `*_darwin.go` (cgo where needed) and `*_linux.go` hold the real backends. `*_other.go` are stubs that compile everywhere else, and on macOS without a C compiler, and fail at startup with one sentence instead of failing to build. Shared code must not name a platform's tools or settings; ask the package instead (`clipboard.PasteKeys`, `audio.SoundSettings()`, `audio.Backend()`).

| Package | macOS | Linux |
|---|---|---|
| `internal/audio` | AudioQueue (`aq_darwin.c`), afplay beeps | One `parecord --raw` process per recording (PulseAudio, or PipeWire through pipewire-pulse); generated tones through `pacat` |
| `internal/hotkeys` | CoreGraphics key state (`keys_darwin.c`) | The X server's key map through xgb when `DISPLAY` is set and `WAYLAND_DISPLAY` isn't (`x11_linux.go`); otherwise EVIOCGKEY on every `/dev/input` keyboard (`evdev_linux.go`) |
| `internal/clipboard` | pbcopy + osascript Cmd+V | xclip/xsel + xdotool Ctrl+V on X11; on Wayland, wl-copy, then wtype types the text |

## Architecture

**Daemon (`internal/app/daemon.go`).**
- A press starts capture and the start beep.
- A release only stops capture. Everything after it runs, for each `hold`, in an ordered background queue: the dial result, flushing the audio, `Finish`, and the paste. So the next hold can record at once, and results paste in the order they were spoken, each once the hotkey is up (`waitKeysUp`).
- Skip paths, checked first: a cancelled hold (another key pressed), a quick press under 400 ms, no audio at all, and silence below RMS 150. None of them transcribes. A hold cancelled after 3 s or more is saved; taps, quick presses and silent holds never are, because there's one slot and they would overwrite a failure's recording.
- Failures save `~/.config/t2/last-recording.wav` (0600). There is one slot, and the next clean success deletes it. `WriteWAV` writes through `os.CreateTemp` and a rename: writing the path directly gives 0644 under the usual umask, and an existing file keeps its mode, which would expose a recording of the user's voice.
- One instance runs at a time, enforced by an flock on `~/.config/t2/t2.lock`.
- `activeHold` has no lock: only `OnPress` and `OnRelease`, on the hotkey goroutine, touch it, and `Cleanup` after `Listen` has returned. A queued step whose hold never dialled must not wait for a dial result, or every later recording hangs behind it.

**Sink (`internal/app/sink.go`).** The capture goroutine only appends audio. A per-recording sender goroutine streams it to the session. That way a stalled WebSocket write can neither overflow capture nor look like a stuck stop. Frames are 60–800 ms, with the last one padded: the API closes the session (3007) on frames outside 50–1000 ms. `recording.captured` is append-only: the sender reads frames from it outside the lock and pads the last one in a copy.

**Audio (`internal/audio`).**
- `Stream` is the backend interface; `OpenStream` opens the platform's backend for each recording, on the current default microphone.
- The capture loop never blocks inside the audio layer: it polls `Available` and reads only whole chunks. On macOS the AudioQueue callback (`aq_darwin.c`) only copies into the mutex-guarded ring that Go polls; it must never call into Go or block, or the CoreAudio thread can deadlock.
- `Recorder.Stop` bounds its waits. If a stream won't close, `Outcome.Wedged` is set, and the daemon finishes the recording, waits 10 s, then re-execs itself (`restartProcess`). That's limited to 3 times an hour, counted in `T2_RESTART_TIMES`, and `--reset-key` is dropped from the new argv. If that variable can't be set, the restart is skipped, since the limit could never be reached. A press while wedged plays no beep, because the player would be left a zombie at exec. The restart waits for released recordings first, because exec kills them.
- This watchdog exists because PortAudio's CoreAudio backend deadlocked in `Pa_StopStream` and left t2 deaf until restarted. AudioQueue replaced PortAudio for that reason. On Linux, Close kills `parecord`, so it can't hang, and `Pdeathsig` stops the microphone staying open if t2 dies.

**Hotkeys (`internal/hotkeys`).**
- One poller (`simple.go`, every 100 ms) runs over two per-platform probes, `ctrlShiftDown` and `otherKeyDown`, so a hold behaves the same everywhere:
  - Ctrl+Shift alone starts it;
  - Alt or Super (Cmd or Option on macOS) with it rejects it. They aren't merely ignored, because Cmd+Ctrl+Shift+4 is screenshot-to-clipboard, and a recording would race it for the pasteboard;
  - any other key cancels it at once, also one already down on the first poll that sees Ctrl+Shift: that poll emits the press and falls through to the held case, which cancels it. Skipping that poll instead left the hold waiting, and a quick Ctrl+Shift+A started a recording as soon as A came up while Ctrl+Shift were still held;
  - a hold is capped at `MaxHold` (5 minutes).
- After a cancel or the cap, the keys are ignored until they physically come up, so a stuck modifier can't keep the microphone open.
- Press and release edges are never dropped (`emitBlocking` has no `default:` case): a lost release leaves the microphone recording with nothing to stop it.
- The `/dev/input` path starts even with no keyboard, unless a device was refused for lack of permission (then it stops with the `input` group message) or t2 runs under WSL (then it stops saying Windows keystrokes never reach Linux). WSL is detected from `WSL_DISTRO_NAME` or `microsoft` in the kernel release; the variable lets a Docker run fake it. With no `event*` node at all, the startup line says the machine has no input devices, since "no keyboard yet" was what left WSL users waiting. The 3 s rescan picks up a keyboard plugged in later. When X11 fails and t2 falls back to `/dev/input`, the startup line carries the X error, which was otherwise lost. Refused devices are retried on every rescan, because a node is briefly root's before udev hands it to the `input` group.
- On Wayland, no program can see keys typed into another program's window, X11 programs under XWayland included. That's why Wayland uses `/dev/input`, which needs the `input` group. The GlobalShortcuts portal was rejected for two reasons: a trigger can't be modifier-only, and it can't report the cancel.

**Clipboard (`internal/clipboard`).**
- On Wayland, t2 types the text (`wtype -`, reading stdin) instead of sending Ctrl+V. GTK3 apps, Mousepad among them, ignore every shortcut wtype sends: wtype presses keys from a keymap it generates, which GTK3's shortcut matching misses, while typed characters arrive intact. Seen on labwc and Sway. The text is still copied first, as the fallback, and a failed copy doesn't stop the typing.
- wtype runs with `LC_ALL=C.UTF-8`. In a locale that isn't UTF-8 it stops at the first non-ASCII character and still exits 0.
- On macOS, when Windows App (`com.microsoft.rdc.macos`) is frontmost and not full screen, the paste script brings Finder to the front and Windows App back before Cmd+V. A user reported (#33) that Windows App pastes an older clipboard entry into the remote session while t2 reports "Pasted", and that refocusing it by hand fixes it. The cause is unknown and the failure wasn't reproduced outside t2; the reporter confirmed that v1.4.2-rc.1, which added the refocus, fixed it. Full screen is left out because the switch moves to another Space and Finder ends up in front, so Cmd+V went to Finder (seen with TextEdit). The script checks that Windows App is still frontmost just before the keystroke and otherwise sends nothing and returns `ErrCopiedOnly`. `-v` logs the frontmost app, what was done, timings, and, for Windows App, whether `pbpaste` still returns the transcript after the paste. The frontmost check costs about 10 ms per paste. Loading AppKit into the script to read the pasteboard's change count would cost about 300 ms, which is why `pbpaste` is used instead.
- GNOME and KDE on Wayland accept no synthetic keystrokes. There, `PasteOnce` returns `ErrCopiedOnly`, which the daemon reports as "Copied", not as a failure.
- Don't capture the output of the Linux clipboard tools. They fork a child that keeps serving the text and inherits any output pipe, so collecting stdout or stderr waits until the next copy.
- Never wait for a tool without a limit, not even after killing it: `runForAtMost` stops waiting at the limit and leaves the reaping to a goroutine. On macOS an osascript stayed stuck while exiting for hours after it had pasted; a process in that state can't be killed, so `Wait`, and `exec.CommandContext` with it, never returned, and every later dictation queued behind it without a word. The paste script's answer counts as soon as its line is read (`scriptAnswerWithin`), and so does its `execution error:` line, whether or not osascript exits: System Events was once stuck too, and every script failed at once with -600 and then hung. The script gets 15 s, because the refocus can take about 9 s; pbcopy and pbpaste get 3 s. A script without an answer by then is killed, so its keystroke can't arrive after the user has pressed Cmd+V.
- On Linux every tool gets 3 s, because wl-copy can hang on GNOME. Typing gets 3 s plus 50 ms a character: wtype types about 4 ms a character on a Pi 5, and being stopped partway leaves the text half typed, which is reported as a failure, not as "Copied".

**Transcription (`internal/transcription`).**
- Turn detection tolerates thinking pauses (`max_turn_silence` 5000 ms, `min_turn_silence` 700 ms, `end_of_turn_confidence_threshold` 0.85), so a dictation isn't split into one capitalised sentence per pause. The key release ends the last turn anyway.
- These can be tuned with `T2_MAX_TURN_SILENCE_MS`, `T2_MIN_TURN_SILENCE_MS` and `T2_END_OF_TURN_CONFIDENCE`. `T2_TURN_DEFAULTS=1` uses the server's defaults.
- The Begin message doesn't carry the speech model, so the model shown by `-v` is blank.
- Billing safety nets: the session URL sets `inactivity_timeout=30`, so if t2 dies without terminating, billing stops after 30 s instead of at the 3-hour cap. `Finish` closes the socket even when the wait for termination fails. `terminationTimeout` is a safety net, not a latency setting: shortening it loses the last turn's punctuation.
- The dial has its own 5 s connect and handshake timeouts. gorilla's default dialer waits 45 s with no connect timeout, which hangs a press on a dead network.
- Formatted turns and drafts are kept apart (`formattedByTurn`, `latestDraftByTurn`): when they shared one map, a new draft overwrote the transcript. The first error is kept, not the last, because the server sends an Error frame with the reason and then a bare 1008 close.

**Startup checks.** `Daemon.Run` collects `audio.Limitation()` and `clipboard.Limitation()` before starting the hotkey, and prints them even when that start fails, so a machine missing several things learns all of them in one run. On Linux, `audio.Limitation` asks `pactl` for the sources and warns when there is no microphone (only `.monitor` sources), when the default source is a monitor, or when the sound server can't be reached. `parecord` records a monitor without complaint, so without this check a machine with no microphone recorded what it was playing.

**Diagnostics.** `T2_FRAMES_PER_BUFFER=32 t2` runs with 32-frame capture buffers (default 1024, allowed 32–8192). That was the setting that made the PortAudio deadlock reproducible.

## Pull requests

- `.github/workflows/pull-requests.yml` (`Linked issue`) fails a pull request that links no issue: write `Closes #<issue>` in its description. Dependabot's pull requests are exempt.
- `.github/workflows/workflow-guard.yml` (`Workflow guard`) fails a pull request that changes `.github/`, `scripts/`, `proctor/`, `.gitattributes`, `.gitmodules`, `.lfsconfig` or a `CODEOWNERS` file, the files that define its own checks, until `bezmoradi` adds the `review-override` label after its latest push; a later push needs the label added again. It runs on `pull_request_target`, so it always runs main's copy, and a change to it takes effect once merged.

## Releases

- The version lives only in `internal/version/version.go` (`VERSION`, a constant, so not set by ldflags). `release.sh` and the release workflow refuse a tag or version that isn't `VERSION`. Versions up to v1.3.1 read that file on main for their update check, so keep the line as `const VERSION = "v…"`.
- The update check (`version.NotifyIfOutdated`, run in a goroutine at startup) asks `https://api.github.com/repos/bezmoradi/t2/releases/latest`, so it announces only a published release, the one the hint's `install.sh` installs. It ignores drafts and prereleases, prints nothing on any error, non-200 response or after the client's 5 s timeout, and is off when `T2_NO_UPDATE_CHECK`, `CI` or `GITHUB_ACTIONS` is set to a non-empty value. To try it, point `latestReleaseURL` at a local server in a copy of the repository.
- The steps to cut a release are in `docs/development.md`'s Release section.
- `.github/workflows/release.yml` runs on a `v*` tag on main pushed by the owner. Its `proctor` job runs no tests: it waits for the Proctor run that main's push of the tagged commit started (`proctor.yml`) and fails unless that run and its `Proctor verdict` job passed, so tag a commit whose push to main ran Proctor. Meanwhile `version` checks the owner and the tag, then a linux job (ubuntu-24.04, no cgo) and a darwin job (macos-26, arm64, cgo) build and check the archives, so the builds don't wait out the Proctor run. `assemble` needs `proctor` as well as both builds: nothing is checksummed, signed or drafted before Proctor passed. `assemble` writes `SHA256SUMS` and renders `install.sh` with `scripts/release-install.sh`, `attest` signs, `draft` drafts. Each job gets only the permissions it uses.
- Both darwin archives are built on the one arm64 runner: with `GOARCH=amd64` the go command passes `-arch x86_64` to clang, and the SDK holds both architectures. That avoids depending on GitHub's Intel macOS images. The amd64 program isn't run in CI; the job checks its architecture with `lipo` and that it links AudioToolbox.
- `MACOSX_DEPLOYMENT_TARGET=13.0` matches Go's own minimum. Without it a cgo build is marked for the runner's macOS version (`vtool -show-build` shows `minos`), and older Macs refuse it.
- `scripts/install.sh` is a template: `release-install.sh` replaces its `@VERSION@` and `@SHA256_<OS>_<ARCH>@` lines, and the unrendered script stops. It has no test hook: to try a release locally, serve the folder on 127.0.0.1 and run a copy with the base URL changed and `--proto '=https' --tlsv1.2` dropped, installing into a fresh `T2_INSTALL_DIR`.
- `.github/rulesets/main.json` and `tags.json` are the rulesets applied on GitHub: on main, no deletion or force push, every change through a pull request merged by squash, and the `claude-review`, `Linked issue`, `Workflow guard` and `Proctor verdict` checks passing on a branch that is up to date with main, with no bypass; `v*` tags can be created, moved or deleted only by repository admins. Change them on GitHub and here together.

## Platform status

- **macOS:** supported.
- **Linux:** X11, and Wayland with the `input` group. Tested in Docker (Xvfb, a uinput keyboard, a PulseAudio null sink, a headless Sway; one live dictation pasted on X11), and on a Raspberry Pi 5 with labwc over SSH: a uinput keyboard and a null-sink microphone, with live dictations typed into GTK3 apps. Not yet used with a physical keyboard and microphone.
- **Windows:** stubs only.
