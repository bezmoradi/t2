package clipboard

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/bezmoradi/t2/internal/boundedtool"
)

const PasteKeys = "Cmd+V"

const (
	clipboardSettleDelay = 200 * time.Millisecond
	windowsAppBundleID   = "com.microsoft.rdc.macos"
	clipboardToolTimeout = 3 * time.Second
	pasteScriptTimeout   = 15 * time.Second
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
	scriptErrorMarker  = "execution error: "
)

func Limitation() string { return "" }

func CopyText(text string) error {
	if text == "" {
		return fmt.Errorf("empty text")
	}

	cmd := exec.Command("pbcopy")
	cmd.Stdin = strings.NewReader(text)
	if err := boundedtool.RunForAtMost(cmd, clipboardToolTimeout); err != nil {
		return fmt.Errorf("failed to copy to clipboard: pbcopy: %w", err)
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
	answer, err := scriptAnswerWithin(exec.Command("osascript", "-e", pasteScript, windowsAppBundleID), pasteScriptTimeout)
	scriptTook := time.Since(scriptStarted)
	if err != nil {
		return fmt.Errorf("paste keystroke failed (%w, press %s): %w", ErrTextOnClipboard, PasteKeys, err)
	}

	action, frontBundle, _ := strings.Cut(answer, " ")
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

var errScriptFailed = errors.New("osascript failed")

type firstLine struct {
	received []byte
	complete chan string
}

func (f *firstLine) Write(p []byte) (int, error) {
	alreadyComplete := bytes.ContainsRune(f.received, '\n')
	f.received = append(f.received, p...)
	if line, _, found := strings.Cut(string(f.received), "\n"); found && !alreadyComplete {
		f.complete <- line
	}
	return len(p), nil
}

type diagnostics struct {
	mu          sync.Mutex
	text        string
	scriptError chan struct{}
}

func (d *diagnostics) Write(p []byte) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	alreadySignalled := holdsScriptError(d.text)
	d.text += string(p)
	if holdsScriptError(d.text) && !alreadySignalled {
		close(d.scriptError)
	}
	return len(p), nil
}

func holdsScriptError(text string) bool {
	_, message, found := strings.Cut(text, scriptErrorMarker)
	return found && strings.Contains(message, "\n")
}

func (d *diagnostics) explain(err error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if detail := strings.TrimSpace(d.text); detail != "" {
		return fmt.Errorf("%w: %s", err, detail)
	}
	return err
}

func scriptAnswerWithin(cmd *exec.Cmd, limit time.Duration) (string, error) {
	answer := &firstLine{complete: make(chan string, 1)}
	complaints := &diagnostics{scriptError: make(chan struct{})}
	cmd.Stdout = answer
	cmd.Stderr = complaints

	exited, err := boundedtool.StartReapedInBackground(cmd)
	if err != nil {
		return "", err
	}
	select {
	case line := <-answer.complete:
		return line, nil
	case <-complaints.scriptError:
		return "", complaints.explain(errScriptFailed)
	case err := <-exited:
		if err != nil {
			return "", complaints.explain(fmt.Errorf("%w (%w)", errScriptFailed, err))
		}
		return strings.TrimSpace(string(answer.received)), nil
	case <-time.After(limit):
		return "", complaints.explain(fmt.Errorf("osascript %w (%v)", boundedtool.KillWithoutWaitingForExit(cmd), limit))
	}
}

func clipboardContentAfterPaste(text string) string {
	var current bytes.Buffer
	cmd := exec.Command("pbpaste")
	cmd.Stdout = &current
	err := boundedtool.RunForAtMost(cmd, clipboardToolTimeout)
	switch {
	case err != nil:
		return fmt.Sprintf("clipboard unreadable after the paste (%v)", err)
	case current.String() == text:
		return "clipboard still holds the transcript"
	default:
		return fmt.Sprintf("clipboard replaced before or during the paste (%d bytes, transcript %d bytes)", current.Len(), len(text))
	}
}
