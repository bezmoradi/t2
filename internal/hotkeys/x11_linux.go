package hotkeys

import (
	"errors"
	"fmt"
	"io"
	"log"
	"sync"
	"sync/atomic"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

const (
	modifierRowShift   = 0
	modifierRowControl = 2
	modifierRowMod1    = 3
	modifierRowMod5    = 7

	x11FirstKeycode = 8
	x11KeycodeCount = 256
	x11KeymapBytes  = x11KeycodeCount / 8
)

var errIncompleteKeymap = errors.New("the X server sent an incomplete key map")

type x11ModifierKeys struct {
	ctrlKeycodes       []byte
	shiftKeycodes      []byte
	altOrSuperKeycodes []byte
	isModifierKeycode  [x11KeycodeCount]bool
}

type x11Keyboard struct {
	conn *xgb.Conn

	modifierKeys    atomic.Pointer[x11ModifierKeys]
	keyboardChanged atomic.Bool

	reportLostConnection sync.Once
	lostConnection       chan error
}

func openX11() (*x11Keyboard, error) {
	xgb.Logger = log.New(io.Discard, "", 0)

	conn, err := xgb.NewConn()
	if err != nil {
		return nil, fmt.Errorf("cannot connect to the X server: %w", err)
	}
	k := &x11Keyboard{conn: conn, lostConnection: make(chan error, 1)}
	go k.readEventsUntilClosed()

	modifierKeys, err := readX11ModifierKeys(conn)
	if err != nil {
		conn.Close()
		return nil, err
	}
	if len(modifierKeys.ctrlKeycodes) == 0 || len(modifierKeys.shiftKeycodes) == 0 {
		conn.Close()
		return nil, fmt.Errorf("the X keyboard map has no Control or Shift key")
	}
	k.modifierKeys.Store(modifierKeys)
	return k, nil
}

func readX11ModifierKeys(conn *xgb.Conn) (*x11ModifierKeys, error) {
	mm, err := xproto.GetModifierMapping(conn).Reply()
	if err != nil {
		return nil, fmt.Errorf("reading the X modifier map: %w", err)
	}
	keycodesPerRow := int(mm.KeycodesPerModifier)
	keycodesInRow := func(row int) []byte {
		var out []byte
		for _, kc := range mm.Keycodes[row*keycodesPerRow : (row+1)*keycodesPerRow] {
			if kc != 0 {
				out = append(out, byte(kc))
			}
		}
		return out
	}

	m := &x11ModifierKeys{
		shiftKeycodes: keycodesInRow(modifierRowShift),
		ctrlKeycodes:  keycodesInRow(modifierRowControl),
	}
	for row := modifierRowMod1; row <= modifierRowMod5; row++ {
		m.altOrSuperKeycodes = append(m.altOrSuperKeycodes, keycodesInRow(row)...)
	}
	for _, kc := range mm.Keycodes {
		m.isModifierKeycode[kc] = true
	}
	return m, nil
}

func (k *x11Keyboard) readEventsUntilClosed() {
	for {
		event, err := k.conn.WaitForEvent()
		if event == nil && err == nil {
			return
		}
		if _, changed := event.(xproto.MappingNotifyEvent); changed {
			k.keyboardChanged.Store(true)
		}
	}
}

func (k *x11Keyboard) source() string { return "the X server (X11)" }

func (k *x11Keyboard) limitation() string { return "" }

func (k *x11Keyboard) lost() <-chan error { return k.lostConnection }

func (k *x11Keyboard) sessionEnded() bool {
	_, connected := k.keysDown()
	return !connected
}

func (k *x11Keyboard) refreshModifierKeys() error {
	if !k.keyboardChanged.Swap(false) {
		return nil
	}
	modifierKeys, err := readX11ModifierKeys(k.conn)
	if err != nil {
		return err
	}
	k.modifierKeys.Store(modifierKeys)
	return nil
}

func (k *x11Keyboard) queryKeymap() ([]byte, error) {
	r, err := xproto.QueryKeymap(k.conn).Reply()
	if err != nil {
		return nil, err
	}
	if r == nil || len(r.Keys) < x11KeymapBytes {
		return nil, errIncompleteKeymap
	}
	return r.Keys, nil
}

func (k *x11Keyboard) keysDown() ([]byte, bool) {
	err := k.refreshModifierKeys()
	var keys []byte
	if err == nil {
		keys, err = k.queryKeymap()
	}
	if err != nil {
		k.reportLostConnection.Do(func() {
			k.lostConnection <- fmt.Errorf("lost the X server connection, so t2 can't see the keys any more: %w", err)
		})
		return nil, false
	}
	return keys, true
}

func x11Down(keys []byte, kc byte) bool { return keys[kc/8]&(1<<(kc%8)) != 0 }

func x11AnyDown(keys []byte, set []byte) bool {
	for _, kc := range set {
		if x11Down(keys, kc) {
			return true
		}
	}
	return false
}

func (k *x11Keyboard) hotkeyDown() bool {
	keys, ok := k.keysDown()
	m := k.modifierKeys.Load()
	return ok && x11AnyDown(keys, m.ctrlKeycodes) && x11AnyDown(keys, m.shiftKeycodes) && !x11AnyDown(keys, m.altOrSuperKeycodes)
}

func (k *x11Keyboard) otherDown() bool {
	keys, ok := k.keysDown()
	if !ok {
		return false
	}
	m := k.modifierKeys.Load()
	for kc := x11FirstKeycode; kc < x11KeycodeCount; kc++ {
		if !m.isModifierKeycode[kc] && x11Down(keys, byte(kc)) {
			return true
		}
	}
	return false
}
