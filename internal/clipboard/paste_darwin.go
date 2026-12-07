package clipboard

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const PasteKeys = "Cmd+V"

const (
	clipboardSettleDelay = 200 * time.Millisecond
	windowsAppBundleID   = "com.microsoft.rdc.macos"
	pbpasteTimeout       = 3 * time.Second
)

const pasteScript = `property switchAwayBundle : "com.apple.finder"
property frontmostPolls : 40
property frontmostPollInterval : 0.05
property settleAfterRefocus : 0.5

on run argv
	set refocusBundle to item 1 of argv
	set frontBundle to my frontmostBundle()
	if frontBundle is not refocusBundle then
		tell application "System Events" to keystroke "v" using command down
		return "other-app " & frontBundle
	end if
	if my frontWindowIsFullScreen(refocusBundle) then
		tell application "System Events" to keystroke "v" using command down
		return "full-screen " & frontBundle
	end if
	if not (my bringToFront(switchAwayBundle) and my bringToFront(refocusBundle)) then return "not-refocused " & frontBundle
	delay settleAfterRefocus
	if my frontmostBundle() is not refocusBundle then return "not-refocused " & frontBundle
	tell application "System Events" to keystroke "v" using command down
	return "refocused " & frontBundle
end run

on frontWindowIsFullScreen(bundleID)
	try
		tell application "System Events" to return value of attribute "AXFullScreen" of front window of (first application process whose bundle identifier is bundleID)
	on error
		return true
	end try
end frontWindowIsFullScreen

on frontmostBundle()
	try
		tell application "System Events" to set frontBundle to bundle identifier of first application process whose frontmost is true
		if frontBundle is missing value then return "unknown"
		return frontBundle
	on error
		return "unknown"
	end try
end frontmostBundle

on bringToFront(bundleID)
	tell application "System Events"
		set candidates to application processes whose bundle identifier is bundleID
		if candidates is {} then return false
		set frontmost of item 1 of candidates to true
	end tell
	repeat frontmostPolls times
		if my frontmostBundle() is bundleID then return true
		delay frontmostPollInterval
	end repeat
	return false
end bringToFront`

const (
	pastedIntoOtherApp = "other-app"
	refocusFailed      = "not-refocused"
)

func Limitation() string { return "" }

func CopyText(text string) error {
	if text == "" {
		return fmt.Errorf("empty text")
	}

	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(text)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("failed to copy to clipboard: %v", err)
	}

	return nil
}

func PasteOnce(text string, trace func(string)) error {
	copyStarted := time.Now()
	if err := CopyText(text); err != nil {
		return err
	}
	copyTook := time.Since(copyStarted)

	time.Sleep(clipboardSettleDelay)

	scriptStarted := time.Now()
	var result, diagnostics bytes.Buffer
	script := exec.Command("osascript", "-e", pasteScript, windowsAppBundleID)
	script.Stdout = &result
	script.Stderr = &diagnostics
	err := script.Run()
	scriptTook := time.Since(scriptStarted)
	if err != nil {
		detail := strings.TrimSpace(diagnostics.String())
		if detail != "" {
			detail = ": " + detail
		}
		return fmt.Errorf("paste keystroke failed (text is on the clipboard, press Cmd+V): %v%s", err, detail)
	}

	action, frontBundle, _ := strings.Cut(strings.TrimSpace(result.String()), " ")
	if trace != nil {
		line := fmt.Sprintf("front app %s, %s, pbcopy %v, paste script %v",
			frontBundle, action, copyTook.Round(time.Millisecond), scriptTook.Round(time.Millisecond))
		if action != pastedIntoOtherApp {
			line += ", " + clipboardContentAfterPaste(text)
		}
		trace(line)
	}

	if action == refocusFailed {
		return fmt.Errorf("%w (%s didn't come back to the front)", ErrCopiedOnly, frontBundle)
	}
	return nil
}

func clipboardContentAfterPaste(text string) string {
	ctx, cancel := context.WithTimeout(context.Background(), pbpasteTimeout)
	defer cancel()
	current, err := exec.CommandContext(ctx, "pbpaste").Output()
	switch {
	case err != nil:
		return fmt.Sprintf("clipboard unreadable after the paste (%v)", err)
	case string(current) == text:
		return "clipboard still holds the transcript"
	default:
		return fmt.Sprintf("clipboard replaced before or during the paste (%d bytes, transcript %d bytes)", len(current), len(text))
	}
}
