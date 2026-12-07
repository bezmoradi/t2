# Usage

## The API key

The first time you run `t2`, it asks for your AssemblyAI API key:

```text
🔑 AssemblyAI API key not found.
📋 To get your free API key:
   1. Visit: https://www.assemblyai.com
   2. Sign up and get your API key from the dashboard
   3. You get 5 hours of free transcription monthly

🔐 Please enter your AssemblyAI API key (input is hidden):
```

The key is saved to `~/.config/t2/config.json`, readable by you only. t2 reads the key from the first of these that has one:

1. The `ASSEMBLYAI_API_KEY` environment variable.
2. `~/.config/t2/config.json`.
3. The prompt above, whose answer is saved to that file.

No `.env` file is read.

## Dictating

Run `t2`, hold Ctrl + Shift, and speak. When you let go, t2 stops recording, shows its progress while AssemblyAI transcribes the audio, and pastes the text into the app you're in.

- You can start the next dictation straight away. It records from the moment you press, while the previous one is still being transcribed. Results are pasted in the order you spoke them, each once you've let go of the keys.
- Presses shorter than 0.4 seconds are ignored, and never connect to AssemblyAI.
- Pressing any other key while holding Ctrl + Shift (a shortcut such as Ctrl + Shift + Tab) stops the recording at once, without transcribing it. If you had been talking for 3 seconds or more, the audio is saved, as below.
- If a recording can't be transcribed in full (no network, a dropped connection, a cancelled dictation), the audio is saved to `~/.config/t2/last-recording.wav`, readable by you only. There is one such file: the next failure replaces it, and the next successful transcription deletes it.
- Only one t2 can run at a time; a second one exits with a message.

## Pasting on Linux

| Session | What happens |
|---|---|
| X11 | Pasted with Ctrl + V |
| Wayland on labwc, Sway, Hyprland, COSMIC, niri and other compositors with the virtual-keyboard protocol, with `wtype` installed | Typed into the app, as if from a keyboard, and also copied to the clipboard |
| Wayland on GNOME or KDE Plasma | Copied to the clipboard; press Ctrl + V yourself. These desktops don't accept keystrokes sent by other programs |

On Wayland, t2 types the text instead of pressing Ctrl + V, because GTK3 apps, such as Mousepad, ignore shortcuts sent by `wtype`. Typing takes a moment: about 4 seconds per 1,000 characters on a Raspberry Pi 5. Wait for it to finish before you type, or your keys land in the middle of it.

On X11, most terminals paste with Ctrl + Shift + V instead, so in a terminal the Ctrl + V that t2 sends does nothing useful. Press Ctrl + Shift + V; the text is on the clipboard.

On GNOME under Wayland, `wl-copy` has to briefly open a window to reach the clipboard. If that doesn't work, t2 gives up after 3 seconds, says so, and prints the text.

## Pasting into Windows App on macOS

When Microsoft's Windows App (the Remote Desktop client) is in front, t2 brings Finder forward, then Windows App back, before pressing Cmd + V. One user found that otherwise Windows App could paste an older clipboard entry into the remote session, and that switching away and back fixed it. You'll see the window flicker, and the paste comes about a second later than in other apps.

- If Windows App doesn't come back to the front, t2 presses nothing and says the text was copied: press Cmd + V yourself.
- In full screen, t2 doesn't switch apps, because switching moves to another Space and the paste would land in Finder. It presses Cmd + V as in any other app. If older text arrives, click another app, click back into Windows App, and press Cmd + V.
- `t2 -v` prints a `paste:` line for each paste, saying what t2 did and whether the clipboard still held the transcript afterwards. Include it when you report a problem.

## Commands

```sh
t2 --version       # print the version
t2 --show-config   # print where the configuration is, with the key masked
t2 --reset-key     # remove the saved key; t2 then asks for a new one
```
