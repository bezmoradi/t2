# CLAUDE.md

Guidance for Claude Code in this repository. User-facing setup and behaviour are in README.md and `docs/` (install, usage, development); this file covers what the code doesn't make obvious.

T2 (Talk to Text) is a Go CLI daemon: hold Ctrl+Shift to record, release to have it transcribed on the same computer (NVIDIA Parakeet TDT 0.6B v2, English only, on the Neural Engine of an Apple silicon Mac with macOS 14 or later, and in sherpa-onnx everywhere else), and the text is pasted into the focused app. It runs on macOS (cgo) and Linux (no cgo).

## Commands

```bash
go build -o t2 ./cmd/t2          # build
go run -race ./cmd/t2 -v         # run from source; -v prints timings and chunks
go install github.com/bezmoradi/t2/cmd/t2@main
scripts/release.sh 1.3.1 /tmp/t2-dist   # local release, clean checkout on macOS: four archives, install.sh, SHA256SUMS

git config core.hooksPath .githooks   # once per clone: the staged files before each commit, and the cgo build before each push on a Mac

sh scripts/verify.sh             # every check a machine can run; the ones below are its parts
scripts/check-comments.py        # before any commit
scripts/proctor-as-ci.sh         # the Proctor suite on the committed HEAD, the way the pipeline runs it
sh scripts/check-go.sh modules   # before any commit: build, vet, gofmt, go mod tidy, go fix
sh scripts/check-go.sh cross     # before any commit: build and vet for every platform, without cgo
sh scripts/lint.sh go            # before any commit: golangci-lint for every platform
```

Running the real binary creates `~/.config/t2` (mode 0700) and its lock file, and exits if another t2 holds the lock. The folder comes from the user database (`os/user`), not `$HOME`, so a temporary `HOME` doesn't isolate a run: it still takes the real lock, and a failed dictation replaces the user's saved recording. Run experiments in a container, or as another user. The speech engine and model are in `~/.local/share/t2`, found the same way.

## Testing

The project has no Go tests; don't add them. Verify a change by vetting and building every platform, then by running the real binary. The end-to-end suite in `proctor/` runs t2 on Linux in a Docker container through Proctor, and CI runs it on every pull request and every push to main; `.claude/rules/proctor.md` says how to run it and what it can't check.

Linux can be run end to end in Docker (`golang:1.27-bookworm`):

- **Microphone:** a PulseAudio null sink, with its monitor as the default source and speech played into it with `paplay --latency-msec=20`. A null sink runs in 2 s blocks unless some stream asks for low latency, which delays the first audio by up to 2 s. Keep `pacat --latency-msec=20 -d <sink> < /dev/zero` running. PulseAudio run under `su` needs `XDG_RUNTIME_DIR` set, as a login session would.
- **X11 keys:** Xvfb plus `xdotool keydown`/`keyup`. t2 polls every 100 ms, and `xdotool key` taps for about 12 ms, so it's usually missed. Hold other keys for 150 ms, as a person does.
- **The /dev/input path:** a uinput virtual keyboard in a `--privileged` container with `-v /dev/input:/dev/input`, and `WAYLAND_DISPLAY` set so t2 takes that path. The Debian image has no `input` group; create it.
- **The speech model:** mount a downloaded `~/.local/share/t2` read-only, or use the suite's stand-in engine (`proctor/environments/desk/engine/stand-in.c`), which answers from a script.
- **Paste:** check the text in a real app, not the tool's exit status, and include a GTK3 app (a `python3-gi` `Gtk.Entry` that prints its text works): GTK3 ignores shortcuts from wtype while GTK4 takes them. A headless Sway runs in Docker (`WLR_BACKENDS=headless WLR_LIBINPUT_NO_DEVICES=1 WLR_RENDERER=pixman sway`, as a non-root user). The container has no `LANG`, which is what exposed wtype's locale bug.

## Constraints

- **No comments in the code, ever.** That covers every file git tracks except Markdown: no doc comments, no docstrings, no inline comments, no commented-out code, no lint or type suppression (`//nolint`, `# shellcheck`, `# type: ignore`, a `#pragma` that turns a warning off), and no version comment after a pinned action's SHA. A comment drifts from the code it describes, so the code is the only source of truth. Make names, named constants, types and small functions say what a comment would have said. The only exceptions are lines the toolchain reads: `//go:build` in Go and C files, `//go:embed`, `// indirect` in `go.mod`, the `#cgo` and `#include` lines of a cgo preamble directly above `import "C"`, and a script's `#!` line. `scripts/check-comments.py` enforces this on the staged files in the `.githooks/pre-commit` hook and in CI (the `No comments` step of `Static checks`), and fails on a file type it doesn't know: teach it to read the new type, never to skip it. Ask the owner before code needs `//export`. C and Objective-C code goes in `.c`, `.m` and `.h` files (`aq_darwin.c`, `keys_darwin.c`, `parakeet_darwin.m`), never in the preamble. A constraint the code can't express goes in this file, not in a comment.
- **Nothing the user says leaves the computer.** There is no cloud service and no fallback to one. The only requests t2 makes are the update check and the one download, which it asks for first.
- **The speech engine and model** are pinned in `internal/speechfiles/pinned.go`: versions, URLs, sizes and SHA-256 sums. They are never in the binary, the repository or the release archives. A download goes to `.unfinished-download` beside its final place, each file is checked before it's used, and the folders are renamed into place last, so a folder that exists is complete. To move to another version, change `engineName`, `modelName` or `neuralModelName` too, or an older folder is taken for the new one.
- **The model is CC BY 4.0**, so the README credits NVIDIA, links the licence and says which conversion t2 uses. Keep that when changing models.
- **Text from the speech engine** (transcripts, error messages) goes through `transcription.Sanitize` (or the daemon's `errText`) before it's printed or pasted, because it can contain terminal control characters. The update check's response is capped at 1 MiB. The update check prints a tag only once it parses as `vMAJOR.MINOR.PATCH`.
- **The paste keystroke, or the typing on Wayland, is sent once and never retried.** osascript and the Linux tools can report a failure after the keys were delivered, and a second paste corrupts what the user is typing. The text stays on the clipboard either way.
- **No cgo on Linux.** `go install` there must work with no C compiler and no `-dev` packages, and the release's linux archives are built with `CGO_ENABLED=0`. That's why the X11 poller uses `github.com/jezek/xgb` instead of Xlib, why capture and beeps run `parecord` and `pacat`, and why the speech engine's library is loaded with `github.com/ebitengine/purego`. purego makes the Linux program link dynamically against glibc, so it doesn't start on musl distributions; the engine needs glibc there anyway.
- **Toolchain:** go.mod names the Go patch release that every build uses, in CI, in the Proctor suite and in a release; keep it at the newest, for its security fixes. It pins `godebug x509sslcertoverrideplatform=0` so certificate checks stay on Apple's verifier.

## Platform split

Files are split by build constraint. `*_darwin.go` (cgo where needed) and `*_linux.go` hold the real backends. `*_other.go` are stubs that compile everywhere else, and on macOS without a C compiler, and fail at startup with one sentence instead of failing to build. Shared code must not name a platform's tools or settings; ask the package instead (`clipboard.PasteKeys`, `audio.SoundSettings()`, `audio.Backend()`).

| Package | macOS | Linux |
| --- | --- | --- |
| `internal/audio` | AudioQueue (`aq_darwin.c`), afplay beeps | One `parecord --raw` process per recording (PulseAudio, or PipeWire through pipewire-pulse); generated tones through `pacat` |
| `internal/hotkeys` | CoreGraphics key state (`keys_darwin.c`) | The X server's key map through xgb when `DISPLAY` is set and `WAYLAND_DISPLAY` isn't (`x11_linux.go`); otherwise EVIOCGKEY on every `/dev/input` keyboard (`evdev_linux.go`) |
| `internal/transcription` | Core ML on the Neural Engine (`parakeet_darwin.m`) on arm64 with macOS 14 or later, otherwise sherpa-onnx | sherpa-onnx |
| `internal/clipboard` | pbcopy + osascript Cmd+V | xclip/xsel + xdotool Ctrl+V on X11; on Wayland, wl-copy, then wtype types the text |

## Architecture

**Daemon (`internal/app/daemon.go`).**

- A press starts capture and the start beep.
- A release only stops capture. Everything after it runs, for each `hold`, in an ordered background queue: waiting for the transcript, and the paste. The last piece starts transcribing at the release, not at its turn in the queue. So the next hold can record at once, and results paste in the order they were spoken, each once the hotkey is up (`waitKeysUp`).
- Skip paths, checked first: a cancelled hold (another key pressed), a quick press under 400 ms, no audio at all, and silence below RMS 150. None of them transcribes. A hold cancelled after 3 s or more is saved; taps, quick presses and silent holds never are, because there's one slot and they would overwrite a failure's recording.
- Failures save `~/.config/t2/last-recording.wav` (0600). There is one slot, and the next clean success deletes it. `recordingKeeper` (`recording_keeper.go`) owns that file: nothing else writes or deletes it.
- Leaving loses no recording. The keeper tracks every released recording that isn't delivered yet; at the first signal, or before a watchdog restart, it writes them all, joined in spoken order, and rewrites the file as each one is delivered. It writes before waiting, so a kill during the wait or the 15 s limit still finds the file there. The second signal writes once more, with the recording whose microphone is still being stopped (`Recorder.Stop` can take 5 s when it hangs), and nothing changes the file after that. A hold interrupted by the signal joins them even when it's silent, unless it's under 400 ms. After the wait it's sealed, so a result that arrives while `main` returns can't delete what was kept.
- `WriteWAV` writes through `os.CreateTemp` and a rename: writing the path directly gives 0644 under the usual umask, and an existing file keeps its mode, which would expose a recording of the user's voice.
- One instance runs at a time, enforced by an flock on `~/.config/t2/t2.lock`.
- `activeHold` has no lock: only `OnPress` and `OnRelease`, on the hotkey goroutine, touch it, and `Cleanup` after `Listen` has returned.

**Sink (`internal/app/sink.go`).** The capture goroutine only appends audio. A per-recording goroutine transcribes it, so a slow engine can neither overflow capture nor look like a stuck stop. It waits for the release, except that each time more audio is waiting than the engine's longest piece it transcribes one while the keys are still held, cut at the quietest 200 ms between the engine's limits (`Engine.NextSegmentBytes`, `limitsByEngine`). The pieces keep the wait after a long dictation short and the memory bounded: in one piece, 5 minutes took 5 GB and more than 2 minutes on a Pi 5. `recording.captured` is append-only, so a piece is read outside the lock.

**Audio (`internal/audio`).**

- `Stream` is the backend interface; `OpenStream` opens the platform's backend for each recording, on the current default microphone.
- The capture loop never blocks inside the audio layer: it polls `Available` and reads only whole chunks. On macOS the AudioQueue callback (`aq_darwin.c`) only copies into the mutex-guarded ring that Go polls; it must never call into Go or block, or the CoreAudio thread can deadlock.
- `Recorder.Stop` bounds its waits. If a stream won't close, `Outcome.Wedged` is set, and the daemon finishes the recording, waits 10 s, then re-execs itself (`restartProcess`). That's limited to 3 times an hour, counted in `T2_RESTART_TIMES`. If that variable can't be set, the restart is skipped, since the limit could never be reached. A press while wedged plays no beep, because the player would be left a zombie at exec. The restart waits up to 15 s for released recordings first, because exec kills them, and saves those still unfinished.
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
- Never wait for a tool without a limit, not even after killing it: `boundedtool.RunForAtMost` (`internal/boundedtool`, for every helper program on both platforms) stops waiting at the limit and leaves the reaping to a goroutine. On macOS an osascript stayed stuck while exiting for hours after it had pasted; a process in that state can't be killed, so `Wait`, and `exec.CommandContext` with it, never returned, and every later dictation queued behind it without a word. The paste script's answer counts as soon as its line is read (`scriptAnswerWithin`), and so does its `execution error:` line, whether or not osascript exits: System Events was once stuck too, and every script failed at once with -600 and then hung. The script gets 15 s, because the refocus can take about 9 s; pbcopy and pbpaste get 3 s. A script without an answer by then is killed, so its keystroke can't arrive after the user has pressed Cmd+V.
- On Linux every tool gets 3 s, because wl-copy can hang on GNOME. Typing gets 3 s plus 50 ms a character: wtype types about 4 ms a character on a Pi 5, and being stopped partway leaves the text half typed, which is reported as a failure, not as "Copied".

**Transcription (`internal/transcription`).**

- `speechfiles.ForThisComputer` chooses the engine, and with it the files to download: the Neural Engine when `NeuralEngineSupported` says so, otherwise sherpa-onnx. There is no fallback from one to the other.
- t2 runs itself as a child, `t2 transcription-helper <engine> <files>`, which keeps the model loaded: in Core ML, or in `libsherpa-onnx-c-api`, loaded with purego. A crash in the native library ends the child, not t2: the recording is saved, and the next one starts a new child. A child that answers with an error is ended too, in case the failure would last. The first load takes about 3 s on a Pi 5, and starts as soon as t2 does.
- Audio goes to the child on stdin (a 32-bit length, then PCM), and JSON replies come back on file descriptor 3, because the library may print to stdout. When t2 exits, however it exits, stdin ends and so does the child, even while it loads: it reads stdin on a goroutine of its own. The child ignores SIGINT, SIGTERM and SIGHUP: Ctrl+C reaches the whole process group, and shutdown still has recordings to transcribe.
- On the Neural Engine (`parakeet_darwin.m`), measured on an M1 against sherpa-onnx on the processor: 0.13 s instead of 0.96 s for 10 s of speech, and with 8 busy processes sherpa-onnx took 2.9 s. On 76 LibriSpeech clips the two made 74 and 77 errors in 3,647 words. Metal, through parakeet.cpp, took 0.6 s, and 3.6 s while the GPU was busy.
- The Core ML encoder takes exactly 15 s of audio, so pieces are cut at 14 s there and 30 s in sherpa-onnx (`limitsByEngine`). Joining overlapping windows instead, as FluidAudio does, lost the last words of some dictations. At least 2 s is left after a cut, because the model invents words such as "Yeah." for a second or so of near silence: with 1 s, 6 of 96 dictations of 14 to 15 s that ended in a pause got one, with 2 s none did. It can still happen when a whole recording waits at once, as while the model loads. Leaving 4 s made more errors.
- Only the encoder runs on the Neural Engine. The other three models are small and run on the processor.
- macOS compiles the encoder for the Neural Engine on the first load, 43 s on an M1 and 75 s on a busy one, and keeps the result per model folder and program name (partly in `~/Library/Caches/<program name>`), so a build under another name waits again. That's why loading gets 10 minutes there and t2 says why it waits after 5 s, and when it's ready: without that second line, a first dictation that was pasted 45 s late looked like t2 not working.
- sherpa-onnx's own programs don't fit: `sherpa-onnx-offline` loads the model for every run and reads only regular files, and `sherpa-onnx-offline-websocket-server` listens on every network interface.
- `offlineRecognizerConfig` mirrors the start of sherpa-onnx 2.0.4's C struct, and the rest is zeroes, which mean the defaults. When moving to another version, compare the offsets with its `c-api.h` (`offsetof` in a small C program): a wrong one crashes the child.
- Audio shorter than 0.5 s is padded with silence for sherpa-onnx, which crashes on almost none, and audio shorter than 1 s for the Neural Engine, which gets more very short words right that way. 2 s made most of them come back empty.
- Every wait has a limit: 2 minutes to load (10 on the Neural Engine) and 2 minutes a piece, after which the child is killed and the recording saved.

**Startup checks.** `Daemon.Run` collects `audio.Limitation()` and `clipboard.Limitation()` before starting the hotkey, and prints them even when that start fails, so a machine missing several things learns all of them in one run. On Linux, `audio.Limitation` asks `pactl` for the sources and warns when there is no microphone (only `.monitor` sources), when the default source is a monitor, or when the sound server can't be reached. Each `pactl` gets 2 s through `boundedtool`, since one that never exits, even killed, once kept t2 from starting; its output buffers aren't read after a timeout, because the process may still write to them. `parecord` records a monitor without complaint, so without this check a machine with no microphone recorded what it was playing.

**Diagnostics.** `T2_FRAMES_PER_BUFFER=32 t2` runs with 32-frame capture buffers (default 1024, allowed 32–8192). That was the setting that made the PortAudio deadlock reproducible.

## Pull requests

- `.github/workflows/pull-requests.yml` (`Linked issue`) fails a pull request that links no issue: write `Closes #<issue>` in its description. Dependabot's pull requests are exempt.
- The same workflow's `Breaking label` fails a pull request that doesn't carry exactly one of the labels `breaking` and `not-breaking`. `docs/development.md` says what is breaking. Dependabot's count as `not-breaking` when they carry neither. Give the label when you open the pull request: any label starts the Proctor suite again and cancels the run before it.
- `.github/workflows/ci.yml` (`CI`) runs the checks of `scripts/verify.sh` with the same scripts, on every pull request, every push to main, every Monday and by hand. No check's logic or version is in the workflow. A pull request can't merge while one fails.
- `.github/workflows/workflow-guard.yml` (`Workflow guard`) fails a pull request that changes `.github/`, `.githooks/`, `scripts/`, `proctor/`, a linter's configuration, `.gitattributes`, `.gitmodules`, `.lfsconfig` or a `CODEOWNERS` file, the files that define its own checks, until `bezmoradi` adds the `review-override` label after its latest push; a later push needs the label added again. Only the owner adds it: ask for it, and never add it yourself. It runs on `pull_request_target`, so it always runs main's copy, and a change to it takes effect once merged.

- `.github/workflows/claude-code-review.yml` (`Claude Code Review`) reviews a pull request only when the owner asks for it in a new comment, by the instructions in `.github/claude-review.md`. It isn't a required check, but the merge is blocked from that comment until a review of the latest commit passes (`docs/development.md`, Claude review). Never post that comment or dismiss a review yourself.

## Releases

- The version lives only in `internal/version/version.go` (`VERSION`, a constant, so not set by ldflags). `release.sh` and the release workflow refuse a tag or version that isn't `VERSION`. Versions up to v1.3.1 read that file on main for their update check, so keep the line as `const VERSION = "v…"`.
- The update check (`version.NotifyIfOutdated`, run in a goroutine at startup) asks `https://api.github.com/repos/bezmoradi/t2/releases/latest`, so it announces only a published release, the one the hint's `install.sh` installs. It ignores drafts and prereleases, prints nothing on any error, non-200 response or after the client's 5 s timeout (with `-v`, t2 says when the check has finished, whatever came of it), never prints a folder name that `transcription.Sanitize` would change (it then says that the command won't update this copy, and why), and is off when `T2_NO_UPDATE_CHECK`, `CI` or `GITHUB_ACTIONS` is set to a non-empty value. To try it, point `latestReleaseURL` at a local server in a copy of the repository.
- The steps to cut a release are in `docs/development.md`'s Release section.
- `.github/workflows/release.yml` runs on a `v*` tag on main pushed by the owner. Its `checks` job runs no tests: `scripts/require-ci.sh` waits for the CI and Proctor runs that main's push of the tagged commit started (`ci.yml`, `proctor.yml`) and fails unless both passed, Proctor's `verdict` job included, so tag a commit whose push to main ran both. Meanwhile `version` checks the owner, the tag and, for a patch release, that no pull request merged since vX.Y.0 is breaking or unlabelled (`scripts/check-patch-release.sh`), then the linux job builds its archives (no cgo) and the darwin job takes the owner's from the draft release, and both check them with `scripts/check-archives.sh`, which refuses archives of another commit or Go version, without waiting for the runs. `assemble` needs `checks` as well as both, and fails when the two sides' notices, which name the commit and the Go version, differ: nothing is checksummed, signed or drafted before CI and Proctor passed. CI's `Release archives` job builds and checks the linux archives the same way on every pull request (`scripts/check-rehearsal.sh`). `assemble` writes `SHA256SUMS` and renders `install.sh` with `scripts/release-install.sh`, `scripts/check-release.sh` checks the whole, `attest` signs, `draft` drafts. Each job gets only the permissions it uses.
- The owner's Mac builds both darwin archives (`scripts/send-mac-archives.sh`), the owner's decision in issue #57: GitHub sometimes has no macOS machine to give, which would stop a release halfway. With `GOARCH=amd64` the go command passes `-arch x86_64` to clang, and the SDK holds both architectures. `scripts/macho-facts.py` reads the processor, the frameworks and the oldest macOS from the program itself, so Linux checks them too. Only the Mac runs a darwin program, and only its own processor's. The attestation of these two archives proves that the workflow received and checked them, not that GitHub built them; keep the notes and documents saying so.
- `MACOSX_DEPLOYMENT_TARGET=13.0` matches Go's own minimum. Without it a cgo build is marked for the runner's macOS version (`vtool -show-build` shows `minos`), and older Macs refuse it.
- `scripts/install.sh` is a template: `release-install.sh` replaces its `@VERSION@` and `@SHA256_<OS>_<ARCH>@` lines, and the unrendered script stops. It has no test hook: to try a release locally, serve the folder on 127.0.0.1 and run a copy with the base URL changed and `--proto '=https' --tlsv1.2` dropped, installing into a fresh `T2_INSTALL_DIR`.
- `.github/rulesets/main.json` and `tags.json` are the rulesets applied on GitHub: on main, no deletion or force push, every change through a pull request merged by squash, and every check that a pull request reports passing (`Static checks`, `Go`, `Build (ubuntu-24.04)`, `Cross-builds`, `Release archives`, `Vulnerabilities`, `Linked issue`, `Breaking label`, `Workflow guard`, and `verdict`, which stands for all of `proctor.yml`'s jobs) on a branch that is up to date with main, with no bypass; `v*` tags can be created, moved or deleted only by repository admins. Change them on GitHub and here together. The `Required checks` step fails when a job on pull requests isn't required or a required name has no job.

## Platform status

- **macOS:** supported. The Neural Engine was used on an M1 only.
- **Linux:** X11, and Wayland with the `input` group. Tested in Docker (Xvfb, a uinput keyboard, a PulseAudio null sink, a headless Sway; one live dictation pasted on X11), and on a Raspberry Pi 5 with labwc over SSH: a uinput keyboard and a null-sink microphone, with live dictations typed into GTK3 apps. Not yet used with a physical keyboard and microphone.
- **Windows:** stubs only.
