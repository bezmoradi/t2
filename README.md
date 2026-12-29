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

T2 turns your speech into text in the app you're using. Hold Ctrl + Shift, speak, and let go: t2 transcribes the recording on your own computer and pastes the text into the focused app.

Your voice never leaves the machine: there is no account, no key and no cost, and it works offline. It understands English only.

It runs on macOS 13 or later and on Linux, under X11 or Wayland. It doesn't run on Alpine or other distributions built on musl, on Windows, nor under WSL, where keys typed into Windows never reach Linux.

## Install

```sh
curl -fsSL https://github.com/bezmoradi/t2/releases/latest/download/install.sh | sh
```

The script runs on macOS and Linux, on amd64 and arm64, checks the archive's SHA-256, and installs `t2` into `~/.local/bin`. On Linux, t2 also needs a few tools for sound, the clipboard and pasting, and on Wayland the `input` group: [Installation](docs/install.md) lists them, and covers installing somewhere else, updating and verifying the script first.

## Quick start

```sh
t2
```

Run it in a terminal in your desktop session. t2 starts in the background: the command returns as soon as t2 listens for the keys, and you can close the terminal. It doesn't start by itself after you restart the computer.

```sh
t2 stop          # stop it
t2 --foreground  # run it in this terminal instead, and see every dictation and error
```

On a Mac, the app you start t2 from, such as Terminal, needs [a few permissions](docs/install.md#macos).

The first run asks before it downloads the speech model. The same model runs in a different engine depending on the computer, and t2 chooses it:

| Computer | Where the model runs | Download | Memory while t2 runs |
| --- | --- | --- | --- |
| Apple silicon, macOS 14 or later | The Neural Engine, through Apple's Core ML | 464 MB | About 0.1 GB, not counting what macOS itself uses for the Neural Engine |
| Apple silicon on macOS 13, Intel Macs, Linux | The processor, in sherpa-onnx | About 675 MB | About 0.9 GB, up to about 1.6 GB after dictations near 30 seconds or longer |

On the Neural Engine, transcribing doesn't compete with your other programs for the processor, so it stays fast on a busy Mac. [Usage](docs/usage.md#dictating) has the timings.

Then hold Ctrl + Shift, speak, and let go: the text is pasted into the app you're in. Holds shorter than 0.4 seconds are ignored, and pressing any other key while you hold Ctrl + Shift cancels the recording. A low third sound means the text isn't in your app: [Usage](docs/usage.md#in-the-background) says what to do.

## Documentation

- [Installation](docs/install.md): what the script checks, the speech model, installing somewhere else, updating, verifying the script, and what macOS and Linux need.
- [Usage](docs/usage.md): how a dictation works, running in the background, pasting on each Linux desktop, saved recordings, and the commands.
- [Development](docs/development.md): building from source and cutting a release.

## Contributing

We accept issues, not pull requests. Report a bug or suggest an idea or an improvement in an issue, and we analyze it and make the change ourselves: [CONTRIBUTING.md](CONTRIBUTING.md) says how.

## Author

This project is maintained by [Bez Moradi](https://github.com/bezmoradi).

## License

T2 is licensed under [MIT](LICENSE).

The first run downloads these from their publishers; t2 doesn't ship them:

- The speech model is [Parakeet TDT 0.6B v2](https://huggingface.co/nvidia/parakeet-tdt-0.6b-v2) by NVIDIA, licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). On the Neural Engine, t2 uses the [Core ML conversion](https://huggingface.co/FluidInference/parakeet-tdt-0.6b-v2-coreml) made by FluidInference, under the same licence; elsewhere, the [int8 ONNX conversion](https://huggingface.co/csukuangfj/sherpa-onnx-nemo-parakeet-tdt-0.6b-v2-int8) made by the sherpa-onnx project.
- Except on the Neural Engine, the speech engine is [sherpa-onnx](https://github.com/k2-fsa/sherpa-onnx), licensed under [Apache 2.0](https://github.com/k2-fsa/sherpa-onnx/blob/master/LICENSE), with [ONNX Runtime](https://github.com/microsoft/onnxruntime), licensed under [MIT](https://github.com/microsoft/onnxruntime/blob/main/LICENSE).
