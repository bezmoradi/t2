<h1 align="center">⚙️ Engineered, Not Vibe Coded</h1>

<p align="center">
  <img src="https://img.shields.io/badge/Engineered-not%20vibe%20coded-blue?style=for-the-badge" alt="Engineered, not vibe coded">
</p>

## #1 STOP VIBE CODING <img src="https://img.shields.io/badge/Merged-8957e5?style=flat-square&logo=git&logoColor=white" alt="Merged">

```diff
- vibe coded: shipped because it compiled
+ engineered: designed, reviewed, documented
```

<sub>✅ Approved by human reviewers · All checks passed</sub>

# T2 (Talk to Text)

T2 turns your speech into text in the app you're using. Hold Ctrl + Shift, speak, and let go: AssemblyAI's streaming API transcribes the recording, and t2 pastes the text into the focused app.

It runs on macOS 13 or later and on Linux, under X11 or Wayland. It doesn't run on Windows, nor under WSL, where keys typed into Windows never reach Linux.

## Install

```sh
curl -fsSL https://github.com/bezmoradi/t2/releases/latest/download/install.sh | sh
```

The script runs on macOS and Linux, on amd64 and arm64, checks the archive's SHA-256, and installs `t2` into `~/.local/bin`. On Linux, t2 also needs a few tools for sound, the clipboard and pasting, and on Wayland the `input` group: [Installation](docs/install.md) lists them, and covers installing somewhere else, updating and verifying the script first.

## Quick start

```sh
t2
```

The first run asks for your AssemblyAI API key, which a free account at [assemblyai.com](https://www.assemblyai.com) gives you, and saves it to `~/.config/t2/config.json`, readable by you only. Then hold Ctrl + Shift, speak, and let go: the text is pasted into the app you're in. Holds shorter than 0.4 seconds are ignored, and pressing any other key while you hold Ctrl + Shift cancels the recording.

## Documentation

- [Installation](docs/install.md): what the script checks, installing somewhere else, updating, verifying the script, and what macOS and Linux need.
- [Usage](docs/usage.md): the API key, how a dictation works, pasting on each Linux desktop, saved recordings, and the commands.
- [Development](docs/development.md): building from source and cutting a release.

## Author

This project is maintained by [Bez Moradi](https://github.com/bezmoradi).

## License

T2 is licensed under [MIT](LICENSE).
