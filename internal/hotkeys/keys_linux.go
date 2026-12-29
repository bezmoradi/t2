package hotkeys

import (
	"fmt"
	"os"
	"sync/atomic"
)

type keyboard interface {
	hotkeyDown() bool
	otherDown() bool
	source() string
	limitation() string
	lost() <-chan error
}

var openedKeyboard atomic.Pointer[keyboard]

type x11FallbackKeyboard struct {
	keyboard
	x11Err error
}

func (f x11FallbackKeyboard) source() string {
	return fmt.Sprintf("%s\n   X11 isn't used: %v", f.keyboard.source(), f.x11Err)
}

func (f x11FallbackKeyboard) limitation() string { return readingThrough(f.source()) }

func readingThrough(source string) string { return "Reading the keys through " + source }

func openKeyboard() error {
	x11Session := os.Getenv("WAYLAND_DISPLAY") == "" && os.Getenv("DISPLAY") != ""
	var kb keyboard
	if x11Session {
		x, err := openX11()
		if err != nil {
			e, evErr := openEvdev()
			if evErr != nil {
				return fmt.Errorf("%w; %w", err, evErr)
			}
			kb = x11FallbackKeyboard{keyboard: e, x11Err: err}
		} else {
			kb = x
		}
	} else {
		e, err := openEvdev()
		if err != nil {
			return err
		}
		kb = e
	}
	openedKeyboard.Store(&kb)
	return nil
}

func currentKeyboard() keyboard {
	if kb := openedKeyboard.Load(); kb != nil {
		return *kb
	}
	return nil
}

func keyboardSource() string {
	if kb := currentKeyboard(); kb != nil {
		return kb.source()
	}
	return ""
}

func keyboardLimitation() string {
	if kb := currentKeyboard(); kb != nil {
		return kb.limitation()
	}
	return ""
}

func keyboardLost() <-chan error {
	if kb := currentKeyboard(); kb != nil {
		return kb.lost()
	}
	return nil
}

func ctrlShiftDown() bool {
	kb := currentKeyboard()
	return kb != nil && kb.hotkeyDown()
}

func HotkeyDown() bool { return ctrlShiftDown() }

func otherKeyDown() bool {
	kb := currentKeyboard()
	return kb != nil && kb.otherDown()
}
