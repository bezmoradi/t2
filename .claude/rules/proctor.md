---
paths:
  - "proctor/**"
---

# The Proctor suite

`proctor/` checks t2 end to end on Linux inside a Docker container, never on this machine: t2 there runs with its own `~/.config/t2`, a dummy API key, and an AssemblyAI and a GitHub simulated on loopback, so nothing is billed and the owner's lock and saved recording are never touched.

## Run it

```sh
PATH="<proctor build folder>:$PATH" PROCTOR_NO_UPDATE_CHECK=1 proctor validate
PATH="<proctor build folder>:$PATH" PROCTOR_NO_UPDATE_CHECK=1 proctor run
```

- Every driver is one of Proctor's own; the suite has no repository driver and needs no Go to run its drivers. `desk` is the `cli` driver in container mode: the binding's `container` names the instance's desk container and Docker's socket, so each command runs in that container through Docker's API, as the container's user, with only the variables its step gives, and the driver itself tracks it there, passing signals on, killing its process group when it exits, and killing what is left when the driver ends. It starts t2 and reads its output, signals it, writes its stdin, counts t2 processes (`pgrep`), checks and removes the config folder (`stat`, `rm`) and starts the GTK3 entry. `desktop` is the `desktop` driver over `docker exec -i <container>`: it holds Ctrl+Shift with xdotool while `proctor/sounds/speech.wav` (a 2 s 330 Hz tone at 16 kHz) plays into the `mic` null sink, reads the clipboard, finds the entry's window and reads its text through AT-SPI. `files` is the `fs` driver in container mode, reading `/home/desk`, the desk user's home in the container, through Docker's archive API. The streaming API is `proctor-sim ws`, read and scripted through the `fake` driver `stream` (mode `ws`), and the release API `proctor-sim http`, through the `fake` driver `github` (mode `http`); the Proctor build folder on `PATH` must hold `proctor-sim`.
- Every command's `program` is a path in the container, checked there, so nothing of it needs to be on this machine: `up.sh` mounts t2 read-only at `/opt/t2/t2`. Never give a command a bare `t2` looked up on `PATH`.
- `proctor run` builds the image once (`env/prepare.sh`: Debian with Xvfb, PulseAudio, xdotool, xclip, D-Bus with AT-SPI, python3-xlib and a GTK3 entry, under tini, running as the user `desk`); t2 reads its home from the user database, not `HOME`, so its folder is `/home/desk/.config/t2`. socat listens on 443 as `desk` through the `ip_unprivileged_port_start` sysctl, which is namespaced to the container. Then for each instance it cross-builds t2 for the container (`GOOS=linux CGO_ENABLED=0`) into the instance's folder, makes a throwaway CA, starts `proctor-sim http` as the GitHub API, `proctor-sim ws` as AssemblyAI's streaming API, and the container (`env/up.sh`). `--instances 2` runs two containers at once. `proctor mutate --killed-by-only` runs the mutants in `mutants.yaml`.
- CI (`.github/workflows/proctor.yml`) builds t2 in its own job, then runs `proctor run --authoritative --base-environment`: Proctor starts the base commit's `env/` scripts itself, passing `T2_PROCTOR_PROGRAM` (that build), `T2_PROCTOR_PROGRAM_SHA256` (its SHA-256) and `T2_PROCTOR_SIM_BIND=0.0.0.0` with `--environment-var`. `up.sh` then copies that program instead of building one and names it in the binding's `programs`, which Proctor checks against the file (REP-11). The cli driver's `container` stands in for a wrapper (MODE-06) only while Docker reports the container unprivileged, with namespaces of its own, no added capability or device and no mount reaching Docker's socket (`proof sandbox: proven`), so keep `up.sh`'s `docker run` that way. While a pull request changes `proctor/` or a file a cli command names, Proctor starts no cli command (INT-23) until the `approval` job's `proctor ci approval --label review-override --owner bezmoradi` finds the owner's label added after the last push and the run gets `--approved-head`; the release's tag push is approved when the tagged commit is on main. `proctor run --authoritative --rehearse --base-environment --base <commit>` with the same variables tries this on this machine.
- Inside the container `api.github.com` and `streaming.assemblyai.com` resolve to loopback aliases that socat forwards to the host's simulators (ports 18341 and 18342, plus 10 per instance), and t2 trusts only the throwaway CA (`SSL_CERT_FILE`), so a request to the real services can't succeed.
- Needs Docker (on macOS, Docker Desktop with the default socket, `/var/run/docker.sock`, allowed), Go 1.27.4 (to build t2), `openssl` and `curl` on the host; leaves nothing running: `env/down.sh` removes the container and stops both sims.
- `proctor/environments/sims/stream.yaml` holds the streaming sim's routes. The sim hides the `authorization` header (`[redacted]`), so the key t2 sends is checked by the route it matched: `stream` answers only the dummy key the scenarios pass in `ASSEMBLYAI_API_KEY`, and `saved_key` only the key REF-004 types at the prompt. A handshake with any other key gets 404 and counts in `unmatched`, which the session reads claim is 0.

## What it covers

Startup, refusals at the key prompt, the instance lock (a second t2 refused, the lock freed after SIGKILL), clean SIGTERM shutdown, a full dictation (keys held through XTEST, a tone played into a PulseAudio null sink, the streamed session's URL, key and frame sizes, and the text read back from a GTK3 entry through AT-SPI and from the clipboard), skip paths that open no session, sanitising of server text, a refused handshake, an Error frame with a 1008 close, a server that never confirms the end, and the update check against a simulated release API.

## What it can't check

macOS (cgo, AudioQueue, CoreGraphics, osascript), Wayland and `/dev/input` keyboards, wtype, a physical microphone, the restart watchdog after a wedged audio layer, the 5-minute hold cap, the real AssemblyAI API and its billing, and the transcription quality. The update check's hint for a `go install` build isn't covered.
