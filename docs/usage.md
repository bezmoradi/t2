# Usage

## Dictating

Start t2 with `t2` in a terminal in your desktop session. Hold Ctrl + Shift and speak; when you let go, t2 transcribes the audio on your computer and pastes the text into your app.

- Speak English: the model knows no other language.
- Transcribing takes a fraction of the time you spoke: on a Raspberry Pi 5, about 0.7 seconds for 5 seconds of speech, 1.3 for 10 and 4 for 30; on the Neural Engine of an M1 Mac, about 0.1 seconds for 5 seconds of speech, 0.13 for 10 and 0.4 for 30. A dictation longer than 30 seconds (14 on the Neural Engine) is transcribed in pieces, cut at pauses, while you're still speaking, so you wait only for the last piece.
- You can start the next dictation straight away. It records from the moment you press, while the previous one is still being transcribed. Results are pasted in the order you spoke them, each once you've let go of the keys.
- Presses shorter than 0.4 seconds are ignored.
- Pressing any other key while holding Ctrl + Shift (a shortcut such as Ctrl + Shift + Tab) stops the recording at once, without transcribing it. If you had been talking for 3 seconds or more, the audio is saved, as below.
- If a recording can't be transcribed in full (the speech engine failed, the microphone stopped, or you cancelled the dictation), the audio is saved to `~/.config/t2/last-recording.wav`, readable by you only. In the background, so is one whose text could be neither pasted nor copied. A failed paste whose complete text is on the clipboard saves nothing. There is one such file: the next failure replaces it, and the next successful transcription deletes it.
- If you stop t2 before every dictation is finished, or it restarts itself because the microphone hangs, the audio of the unfinished ones is saved to that same file, in the order you spoke them. t2 waits up to 15 seconds for released dictations to finish and takes each one out of the file as its text is delivered. In the foreground, pressing Ctrl + C again quits at once, with the file already written.
- Only one t2 can run at a time; a second one exits with a message.

## In the background

`t2` starts in the background. The command returns as soon as t2 listens for the keys, without waiting for the speech model to load, and you can close the terminal.

- **Starting:** warnings, such as a missing tool, are printed before the command returns. If t2 can't start, the command says why and exits with an error.
- **Stopping:** `t2 stop` works from any terminal. It returns once t2 has saved unfinished dictations and quit.
- **Logging out on Linux with X11:** t2 saves unfinished dictations and quits when the X server goes away, with a low sound if it still can. Run `t2` again in the new session.
- **Restarting the computer:** t2 doesn't start by itself. Run `t2` again.
- **Updating:** the t2 that is running stays the old version until you restart it: run `t2 stop`, then `t2`.
- **Output:** t2 writes no log and shows no transcripts. It doesn't announce new releases there either.

You hear a sound when a recording starts and another when it stops. A third sound follows only when something is left for you to do.

**A high third sound means the text is copied and ready to paste:** press Cmd + V, or Ctrl + V on Linux. Where t2 can only copy the text, as on GNOME and KDE Plasma under Wayland, you hear it after every dictation.

**A low third sound means that something went wrong:** the text didn't arrive complete in your app, the microphone heard nothing, or t2 couldn't record at all.

1. Press Cmd + V, or Ctrl + V on Linux. The text is usually on the clipboard.
2. If it isn't, run `t2 stop` and then `t2 --foreground`, dictate again, and read what t2 prints. The audio may be in the [saved recording](#dictating).

To keep t2 in the terminal, as versions before v1.7.0 did, run `t2 --foreground`. A script or service that starts t2 and expects it to keep running needs that option.

## Pasting on Linux

| Session | What happens |
| --- | --- |
| X11 | Pasted with Ctrl + V |
| Wayland on labwc, Sway, Hyprland, COSMIC, niri and other compositors with the virtual-keyboard protocol, with `wtype` installed | Typed into the app, as if from a keyboard, and also copied to the clipboard |
| Wayland on GNOME or KDE Plasma | Copied to the clipboard; press Ctrl + V yourself. These desktops don't accept keystrokes sent by other programs |

On Wayland, t2 types the text instead of pressing Ctrl + V, because GTK3 apps, such as Mousepad, ignore shortcuts sent by `wtype`. Typing takes a moment: about 4 seconds per 1,000 characters on a Raspberry Pi 5. Wait for it to finish before you type, or your keys land in the middle of it.

On X11, most terminals paste with Ctrl + Shift + V instead, so in a terminal the Ctrl + V that t2 sends does nothing useful. Press Ctrl + Shift + V; the text is on the clipboard.

On GNOME under Wayland, `wl-copy` has to briefly open a window to reach the clipboard. If that doesn't work, t2 gives up after 3 seconds. In the foreground it reports the failure and prints the transcript; in the background it saves the audio.

## Pasting into Windows App on macOS

When Microsoft's Windows App (the Remote Desktop client) is in front, t2 brings Finder forward, then Windows App back, before pressing Cmd + V. One user found that otherwise Windows App could paste an older clipboard entry into the remote session, and that switching away and back fixed it. You'll see the window flicker, and the paste comes about a second later than in other apps.

- If Windows App doesn't come back to the front, t2 presses nothing and says the text was copied: press Cmd + V yourself.
- In full screen, t2 doesn't switch apps, because switching moves to another Space and the paste would land in Finder. It presses Cmd + V as in any other app. If older text arrives, click another app, click back into Windows App, and press Cmd + V.
- `t2 -v` prints a `paste:` line for each paste, saying what t2 did and whether the clipboard still held the transcript afterwards. Include it when you report a problem.

## Commands

```sh
t2                    # start in the background
t2 stop               # stop the running instance, including a foreground one
t2 --foreground       # run in this terminal; Ctrl+C stops it
t2 -v                 # run in the foreground with per-recording diagnostics
t2 --version          # print the version
t2 --download-model   # download the speech model without asking, then exit
```
