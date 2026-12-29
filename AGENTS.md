# Working on T2

Instructions for every coding agent and contributor, whatever tool they use. User-facing setup and behaviour are in README.md and `docs/` (install, usage, development); these files cover what the code doesn't make obvious. This page holds what applies everywhere; read the page for a folder before you change something in it.

| Before you change | Read |
| --- | --- |
| the daemon, audio, hotkeys, clipboard or transcription, or to run t2 in Docker by hand | [internal/AGENTS.md](internal/AGENTS.md) |
| the end-to-end suite | [proctor/AGENTS.md](proctor/AGENTS.md) |
| a workflow or a ruleset, or before you open a pull request | [.github/AGENTS.md](.github/AGENTS.md) |
| the version, or a release or install script | [scripts/AGENTS.md](scripts/AGENTS.md) |

T2 (Talk to Text) is a Go CLI daemon: hold Ctrl+Shift to record, release to have it transcribed on the same computer (NVIDIA Parakeet TDT 0.6B v2, English only, on the Neural Engine of an Apple silicon Mac with macOS 14 or later, and in sherpa-onnx everywhere else), and the text is pasted into the focused app. It runs on macOS (cgo) and Linux (no cgo).

## Commands

```bash
go build -o t2 ./cmd/t2          # build
go run -race ./cmd/t2 -v         # run from source; -v prints timings and chunks
go install github.com/bezmoradi/t2/cmd/t2@main
scripts/release.sh 1.3.1 /tmp/t2-dist   # local release, clean checkout on macOS: four archives, install.sh, SHA256SUMS

git config core.hooksPath .githooks   # once per clone: the staged files before each commit, and the cgo build before each push on a Mac

sh scripts/verify.sh             # every check a machine can run; the ones below are its parts
go run ./scripts/repocheck comments   # before any commit
scripts/proctor-as-ci.sh         # the Proctor suite on the committed HEAD, the way the pipeline runs it
sh scripts/check-go.sh modules   # before any commit: build, vet, gofmt, go mod tidy, go fix
sh scripts/check-go.sh cross     # before any commit: build and vet for every platform, without cgo
sh scripts/lint.sh go            # before any commit: golangci-lint for every platform
```

Running the real binary creates `~/.config/t2` (mode 0700) and its lock file, and exits if another t2 holds the lock. The folder comes from the user database (`os/user`), not `$HOME`, so a temporary `HOME` doesn't isolate a run: it still takes the real lock, and a failed dictation replaces the user's saved recording. Run experiments in a container, or as another user. The speech engine and model are in `~/.local/share/t2`, found the same way.

## Testing

The project has no Go tests; don't add them. Verify a change by vetting and building every platform, then by running the real binary. The end-to-end suite in `proctor/` runs t2 on Linux in a Docker container through Proctor, and CI runs it on every pull request and every push to main; [proctor/AGENTS.md](proctor/AGENTS.md) says how to run it and what it can't check.

## Constraints

- **No comments in the code, ever.** That covers every file git tracks except Markdown: no doc comments, no docstrings, no inline comments, no commented-out code, no lint or type suppression (`//nolint`, `# shellcheck`, `# type: ignore`, a `#pragma` that turns a warning off), and no version comment after a pinned action's SHA. A comment drifts from the code it describes, so the code is the only source of truth. Make names, named constants, types and small functions say what a comment would have said. The only exceptions are lines the toolchain reads: `//go:build` in Go and C files, `//go:embed`, `// indirect` in `go.mod`, the `#cgo` and `#include` lines of a cgo preamble directly above `import "C"`, and a script's `#!` line. `go run ./scripts/repocheck comments` enforces this on the staged files in the `.githooks/pre-commit` hook and in CI (the `No comments` step of `Static checks`), and fails on a file type it doesn't know: teach it to read the new type, never to skip it. Ask the owner before code needs `//export`. C and Objective-C code goes in `.c`, `.m` and `.h` files (`aq_darwin.c`, `keys_darwin.c`, `parakeet_darwin.m`), never in the preamble. A constraint the code can't express goes in the `AGENTS.md` it belongs to, not in a comment.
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

## Platform status

- **macOS:** supported. The Neural Engine was used on an M1 only.
- **Linux:** X11, and Wayland with the `input` group. Tested in Docker (Xvfb, a uinput keyboard, a PulseAudio null sink, a headless Sway; one live dictation pasted on X11), and on a Raspberry Pi 5 with labwc over SSH: a uinput keyboard and a null-sink microphone, with live dictations typed into GTK3 apps. Not yet used with a physical keyboard and microphone.
- **Windows:** stubs only.

## Git worktrees

A second checkout goes in `.worktrees/<name>`, which Git ignores, never in a folder outside the repository or one named after a tool. Remove it once its work is merged. The temporary ones that `.githooks/pre-push` and `scripts/send-mac-archives.sh` make are removed by those scripts.

```sh
git worktree add .worktrees/<name> -b <branch>
git worktree remove .worktrees/<name>
```
