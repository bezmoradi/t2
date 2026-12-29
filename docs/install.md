# Installation

```sh
curl -fsSL https://github.com/bezmoradi/t2/releases/latest/download/install.sh | sh
```

The script:

- runs on Linux and macOS, on amd64 and arm64, and stops with one line on anything else, or when `curl`, `tar`, or `sha256sum` or `shasum` is missing; it needs no Go and no Xcode Command Line Tools;
- downloads the release's archive for your platform, checks it against the SHA-256 written into the script and against the archive's own `SHA256SUMS`, and checks that its `t2 --version` prints the release's version;
- installs `t2` into `~/.local/bin`, without sudo, and prints the line to add to your shell's profile if that folder isn't on your `PATH`;
- on Linux, then warns about each [run-time tool](#linux) that isn't installed, with the package to install;
- stops with one line if anything fails, and leaves the folder as it was.

`latest` is the newest published release that isn't a prerelease; `releases/download/v<version>/install.sh` installs that version.

## The speech model

t2 transcribes on your computer, with NVIDIA's Parakeet TDT 0.6B v2 model (English only). The first run shows the size and asks before downloading. On Linux, Intel Macs and macOS 13, the model runs on the processor, in the sherpa-onnx engine:

```text
🎧 t2 transcribes on this computer, with no account, no key and no cost.
   It needs its speech engine (sherpa-onnx) and model (NVIDIA Parakeet TDT 0.6B v2, English only): a single download of 674 MB.
   Download it now? (y/n):
```

On Apple silicon with macOS 14 or later, it runs on the Mac's Neural Engine, which needs no separate engine:

```text
   It needs its speech model (NVIDIA Parakeet TDT 0.6B v2, English only, for the Neural Engine): a single download of 464 MB.
```

- **Download:** 464 MB from Hugging Face for the Neural Engine; otherwise 671 to 675 MB, depending on the platform, from GitHub and Hugging Face. t2 pins the version and the SHA-256 of every file, so a file that arrives incomplete or different is deleted and never used.
- **Disk:** in `~/.local/share/t2`, about 464 MB for the Neural Engine, and about 17 MB that macOS prepares from it in `~/Library/Caches/t2`. Otherwise about 700 MB, plus about 15 MB while downloading.
- **Memory:** on the Neural Engine, about 0.1 GB while t2 runs, not counting what macOS itself uses for it. Otherwise about 0.9 GB, because the model stays loaded so that a dictation starts transcribing at once. After dictations near 30 seconds or longer it grows to about 1.6 GB and stays there until you quit t2.
- **First start on the Neural Engine:** macOS prepares the model for your Mac, which took 43 seconds on an M1, and 75 while the Mac was busy. It does so again after some macOS updates. Later loads take under a second. In foreground mode, t2 says when the model is ready. Anything you dictate before then is pasted only at that point, into the app you're in by then.
- **Network:** none after the download, except the [update check](#update).

`t2 --download-model` downloads without asking, for a script or a session with no terminal. To remove the speech files, delete `~/.local/share/t2`, and on a Mac also `~/Library/Caches/t2`. If a file in there is damaged, delete `~/.local/share/t2` and run `t2 --download-model` again.

v1.5.0 used sherpa-onnx on every computer. On Apple silicon with macOS 14 or later, a newer t2 asks to download the Neural Engine's model the first time it runs, and no longer uses the earlier files. The same happens when you upgrade such a Mac from macOS 13. Once it works, delete them to free about 700 MB:

```sh
rm -r ~/.local/share/t2/sherpa-onnx-2.0.4 ~/.local/share/t2/parakeet-tdt-0.6b-v2-int8
```

Where no terminal can answer the question, run `t2 --download-model` once after updating t2 or macOS.

On Linux the engine needs glibc 2.17 or later and `libstdc++`, which desktop distributions have. t2 doesn't run on distributions built on musl, such as Alpine.

Versions up to v1.4.3 transcribed through AssemblyAI and saved an API key in `~/.config/t2/config.json`. t2 no longer reads that file or `ASSEMBLYAI_API_KEY`: delete the file, and revoke the key if nothing else uses it. Versions 1.0.x also kept usage statistics in `~/.config/t2/metrics`, which you can delete.

## Install somewhere else

Set `T2_INSTALL_DIR` to the folder to install into:

```sh
curl -fsSL https://github.com/bezmoradi/t2/releases/latest/download/install.sh | T2_INSTALL_DIR="$HOME/bin" sh
```

## Update

Run the install command again, then restart t2, because the one that is running stays the old version. A version before v1.7.0 runs in its terminal, so press Ctrl + C there instead of `t2 stop`:

```sh
t2 stop
t2
```

Each time you start it, t2 checks for a newer release and prints the command that updates the `t2` in the folder it runs from. When it starts in the background, it waits for the answer for up to a second, and otherwise says nothing. If that folder's name holds a character that could disturb the terminal, or t2 can't find the folder, t2 says instead that the command installs into the default folder: set `T2_INSTALL_DIR` yourself, as above, to the folder that holds this `t2`.

To check, `t2` asks `https://api.github.com/repos/bezmoradi/t2/releases/latest` for the latest release, sending only `t2/<version>` as the User-Agent. Set `T2_NO_UPDATE_CHECK=1` to turn the check off; it is off when `CI` or `GITHUB_ACTIONS` is set.

## Check the script first

Download the script and verify that this repository's release workflow made it, with a signed-in [`gh`](https://cli.github.com):

```sh
curl -fsSLO https://github.com/bezmoradi/t2/releases/latest/download/install.sh
gh attestation verify install.sh -R bezmoradi/t2 --signer-workflow bezmoradi/t2/.github/workflows/release.yml
sh install.sh
```

## macOS

The release builds run on macOS 13 Ventura or later and need nothing else installed. The maintainer builds them on their own Mac, and the release workflow checks and signs them, so that signature doesn't prove that GitHub built them. To avoid relying on that, [build from source](development.md#build-from-source).

macOS gives permissions to the app you start t2 from, such as Terminal, not to t2 itself. If you start t2 from another terminal app, that app needs them too. In System Settings, under Privacy & Security, allow it:

- **Microphone**, to record. macOS asks the first time.
- **Automation, for System Events**, to paste. macOS asks the first time.
- **System & App Protection Override**, called Accessibility before macOS 27.3, to press Cmd + V for you. Add the app yourself and choose Override System Protections. Without it, `t2 --foreground` reports `not allowed to send keystrokes`, and the text is only on the clipboard. Apple's Terminal didn't need this on the Mac t2 was tested on.

That last permission is a broad one: everything you run in that app can then control the Mac and see what you type. To avoid giving it to an app you use for other work, start t2 from Terminal. t2 then pastes into any app, and keeps running after you close Terminal.

System Events, the part of macOS that presses the keys, appears to remember a refusal until it quits, about 5 minutes after its last use, and to apply it to other apps as well. So after a refusal, pasting can fail even from an app that has the permission. Allow the app you use, then make System Events start again and dictate once more:

```sh
killall "System Events"
```

## Linux

At run time t2 calls these tools, so install the ones for your session (`echo $XDG_SESSION_TYPE` prints `x11` or `wayland`):

| What for | Tool | Debian / Ubuntu | Fedora | Arch |
| --- | --- | --- | --- | --- |
| Recording and beeps (PulseAudio, or PipeWire with `pipewire-pulse`) | `parecord`, `pacat` | `pulseaudio-utils` | `pulseaudio-utils` | `libpulse` |
| Clipboard on X11 | `xclip` (or `xsel`) | `xclip` | `xclip` | `xclip` |
| Pasting on X11 | `xdotool` | `xdotool` | `xdotool` | `xdotool` |
| Clipboard on Wayland | `wl-copy` | `wl-clipboard` | `wl-clipboard` | `wl-clipboard` |
| Typing on Wayland (labwc, Sway, Hyprland, COSMIC, niri and other compositors with the virtual-keyboard protocol) | `wtype` | `wtype` | `wtype` | `wtype` |

For example, on Ubuntu with X11:

```sh
sudo apt install pulseaudio-utils xclip xdotool
```

At startup, t2 warns about missing clipboard or paste tools, or a sound server with no microphone.

### Wayland and the input group

**On Wayland, t2 needs to be in the `input` group to see Ctrl + Shift.** A Wayland desktop doesn't let one program see keys typed into another, so t2 reads the key state from the kernel's input devices (`/dev/input`) instead:

```sh
sudo usermod -aG input $USER
```

Then log out and back in. Be aware that this lets every program you run read, and also send, every keystroke, not only t2. t2 itself only checks which keys are down, about ten times a second, and never records keystrokes. On X11 none of this is needed: t2 asks the X server, which any program can do.

If no keyboard is connected when t2 starts, it waits and uses one as soon as it's plugged in. If the machine has no input devices at all, t2 still waits, and says so when it starts. It only sees keyboards attached to the machine: keys typed over SSH, or through screen sharing, usually don't reach `/dev/input`.

t2 doesn't work under WSL: keys typed into Windows never reach Linux, so when it finds no keyboard there it stops at startup and says why.
