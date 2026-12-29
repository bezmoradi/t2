package hotkeys

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sync/atomic"
)

type waylandSession struct {
	ended    atomic.Bool
	lost     chan error
	watchErr error
}

func watchWaylandSession(display string) *waylandSession {
	s := &waylandSession{lost: make(chan error, 1)}
	conn, err := connectToCompositor(display)
	if err != nil {
		s.watchErr = err
		return s
	}
	go func() {
		_, err := io.Copy(io.Discard, conn)
		s.ended.Store(true)
		s.lost <- errors.Join(errors.New("the Wayland session ended"), err, conn.Close())
	}()
	return s
}

func connectToCompositor(display string) (net.Conn, error) {
	if !filepath.IsAbs(display) {
		folder := os.Getenv("XDG_RUNTIME_DIR")
		if folder == "" {
			return nil, errors.New("XDG_RUNTIME_DIR isn't set")
		}
		display = filepath.Join(folder, display)
	}
	conn, err := net.Dial("unix", display)
	if err != nil {
		return nil, fmt.Errorf("cannot connect to the Wayland compositor: %w", err)
	}
	return conn, nil
}

type waylandKeyboard struct {
	keyboard
	session *waylandSession
}

func (w waylandKeyboard) limitation() string {
	why := w.keyboard.limitation()
	if w.session.watchErr == nil {
		return why
	}
	unwatched := fmt.Sprintf("t2 can't tell when this session ends, so run t2 stop before you log out: %v", w.session.watchErr)
	if why == "" {
		return unwatched
	}
	return why + ". " + unwatched
}

func (w waylandKeyboard) lost() <-chan error { return w.session.lost }

func (w waylandKeyboard) sessionEnded() bool { return w.session.ended.Load() }
