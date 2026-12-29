package hotkeys

import (
	"errors"
	"fmt"
	"io"
	"log"
	"sync"
	"sync/atomic"
	"time"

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

	x11AnswerLimit = 5 * time.Second
)

var (
	errIncompleteKeymap = errors.New("the X server sent an incomplete key map")
	errServerSilent     = errors.New("the X server doesn't answer")
)

type x11ModifierKeys struct {
	ctrlKeycodes       []byte
	shiftKeycodes      []byte
	altOrSuperKeycodes []byte
	isModifierKeycode  [x11KeycodeCount]bool
}

func (m *x11ModifierKeys) haveCtrlAndShift() bool {
	return len(m.ctrlKeycodes) > 0 && len(m.shiftKeycodes) > 0
}

func (m *x11ModifierKeys) ctrlAndShiftDown(keys []byte) bool {
	return x11AnyDown(keys, m.ctrlKeycodes) && x11AnyDown(keys, m.shiftKeycodes)
}

type x11Look struct {
	keys         []byte
	modifierKeys *x11ModifierKeys
	err          error
}

func (l x11Look) hotkeyDown() bool {
	return l.err == nil && l.modifierKeys.ctrlAndShiftDown(l.keys) && !x11AnyDown(l.keys, l.modifierKeys.altOrSuperKeycodes)
}

type x11Keyboard struct {
	conn *xgb.Conn

	keyboardChanged atomic.Bool

	oneLookAtATime sync.Mutex
	unansweredLook chan x11Look
	askedAt        time.Time
	modifierKeys   *x11ModifierKeys

	reportLostConnection sync.Once
	lostConnection       chan error
}

func openX11() (*x11Keyboard, error) {
	xgb.Logger = log.New(io.Discard, "", 0)

	type opening struct {
		keyboard *x11Keyboard
		err      error
	}
	opened := make(chan opening, 1)
	go func() {
		k, err := connectToX11()
		opened <- opening{k, err}
	}()
	select {
	case o := <-opened:
		return o.keyboard, o.err
	case <-time.After(x11AnswerLimit):
		go func() {
			if tooLate := <-opened; tooLate.err == nil {
				tooLate.keyboard.conn.Close()
			}
		}()
		return nil, errServerSilent
	}
}

func connectToX11() (*x11Keyboard, error) {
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
	if !modifierKeys.haveCtrlAndShift() {
		conn.Close()
		return nil, fmt.Errorf("the X keyboard map has no Control or Shift key")
	}
	k.modifierKeys = modifierKeys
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
	err := k.look().err
	for errors.Is(err, errServerSilent) {
		time.Sleep(pollInterval)
		err = k.look().err
	}
	return err != nil
}

func (k *x11Keyboard) look() x11Look {
	k.oneLookAtATime.Lock()
	defer k.oneLookAtATime.Unlock()
	if k.unansweredLook == nil {
		answer := make(chan x11Look, 1)
		k.unansweredLook = answer
		k.askedAt = time.Now()
		go func() { answer <- k.askServer() }()
	}
	limit := time.NewTimer(time.Until(k.askedAt.Add(x11AnswerLimit)))
	defer limit.Stop()
	select {
	case look := <-k.unansweredLook:
		k.unansweredLook = nil
		if look.err != nil {
			k.reportLostConnection.Do(func() {
				k.lostConnection <- fmt.Errorf("lost the X server connection, so t2 can't see the keys any more: %w", look.err)
			})
		}
		return look
	case <-limit.C:
		return x11Look{err: errServerSilent}
	}
}

func (k *x11Keyboard) askServer() x11Look {
	r, err := xproto.QueryKeymap(k.conn).Reply()
	if err != nil {
		return x11Look{err: err}
	}
	if r == nil || len(r.Keys) < x11KeymapBytes {
		return x11Look{err: errIncompleteKeymap}
	}
	holdGoesOn := k.modifierKeys.ctrlAndShiftDown(r.Keys)
	if !holdGoesOn && k.keyboardChanged.Swap(false) {
		changed, err := readX11ModifierKeys(k.conn)
		if err != nil {
			return x11Look{err: err}
		}
		if changed.haveCtrlAndShift() {
			k.modifierKeys = changed
		}
	}
	return x11Look{keys: r.Keys, modifierKeys: k.modifierKeys}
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
	return k.look().hotkeyDown()
}

func (k *x11Keyboard) hotkeyMayBeDown() bool {
	look := k.look()
	return look.hotkeyDown() || errors.Is(look.err, errServerSilent)
}

func (k *x11Keyboard) otherDown() bool {
	look := k.look()
	if look.err != nil {
		return false
	}
	for kc := x11FirstKeycode; kc < x11KeycodeCount; kc++ {
		if !look.modifierKeys.isModifierKeycode[kc] && x11Down(look.keys, byte(kc)) {
			return true
		}
	}
	return false
}
