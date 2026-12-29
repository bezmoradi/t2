package app

import (
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/bezmoradi/t2/internal/config"
)

const (
	controlSocketName = "t2.sock"
	controlIOTimeout  = time.Second
	lastStopsWithin   = 100 * time.Millisecond
	stopTimeout       = 45 * time.Second
	stopRequest       = "t2 stop\n"
	stopComplete      = "t2 stopped\n"
)

const longestSocketPath = len(syscall.RawSockaddrUnix{}.Path) - 1

func controlPath() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, controlSocketName)
	if len(path) > longestSocketPath {
		return "", fmt.Errorf("the path %s has %d bytes, and this system allows %d for a socket: t2 needs a home folder with a shorter path", path, len(path), longestSocketPath)
	}
	return path, nil
}

type controlListener struct {
	listener      *net.UnixListener
	stopRequested chan struct{}
	accepted      chan []*net.UnixConn
}

func listenForStop() (*controlListener, error) {
	path, err := controlPath()
	if err != nil {
		return nil, err
	}
	if err := removeStaleControlSocket(path); err != nil {
		return nil, err
	}
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return nil, err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		_ = listener.Close()
		return nil, err
	}
	c := &controlListener{listener: listener, stopRequested: make(chan struct{}), accepted: make(chan []*net.UnixConn, 1)}
	go c.acceptStop()
	return c, nil
}

func removeStaleControlSocket(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("%s exists but is not a socket", path)
	}
	conn, err := net.DialTimeout("unix", path, controlIOTimeout)
	if err == nil {
		_ = conn.Close()
		return fmt.Errorf("%s is already accepting connections", path)
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return err
	}
	return os.Remove(path)
}

func (c *controlListener) close() (waiting []*net.UnixConn) {
	if c.listener.SetDeadline(time.Now().Add(lastStopsWithin)) != nil {
		_ = c.listener.Close()
	}
	waiting = <-c.accepted
	_ = c.listener.Close()
	return waiting
}

func (c *controlListener) acceptStop() {
	var waiting []*net.UnixConn
	defer func() { c.accepted <- waiting }()
	for {
		conn, err := c.listener.AcceptUnix()
		if err != nil {
			return
		}
		if conn.SetReadDeadline(time.Now().Add(controlIOTimeout)) != nil || readControlMessage(conn, stopRequest) != nil {
			_ = conn.Close()
			continue
		}
		waiting = append(waiting, conn)
		if len(waiting) == 1 {
			close(c.stopRequested)
		}
	}
}

func readControlMessage(conn net.Conn, expected string) error {
	buf := make([]byte, len(expected))
	if _, err := io.ReadFull(conn, buf); err != nil {
		return err
	}
	if string(buf) != expected {
		return errors.New("unexpected control message")
	}
	return nil
}

func answerStops(waiting []*net.UnixConn, finishedCleanly bool) {
	for _, conn := range waiting {
		if finishedCleanly && conn.SetWriteDeadline(time.Now().Add(controlIOTimeout)) == nil {
			_, _ = io.WriteString(conn, stopComplete)
		}
		_ = conn.Close()
	}
}

func Stop() error {
	path, err := controlPath()
	if err != nil {
		return err
	}
	conn, err := net.DialTimeout("unix", path, controlIOTimeout)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ECONNREFUSED) {
		return errors.New("t2 is not running or is not ready to stop; retry if it is starting or restarting")
	}
	if err != nil {
		return fmt.Errorf("could not contact t2: %w", err)
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(time.Now().Add(stopTimeout)); err != nil {
		return err
	}
	if _, err := io.WriteString(conn, stopRequest); err != nil {
		return fmt.Errorf("could not request shutdown: %w", err)
	}
	if err := readControlMessage(conn, stopComplete); err != nil {
		return fmt.Errorf("t2 did not confirm shutdown: %w", err)
	}
	return nil
}
