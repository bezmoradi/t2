//go:build darwin || linux

package clipboard

import (
	"errors"
	"os"
	"os/exec"
	"time"
)

var errToolTimedOut = errors.New("did not finish in time")

func startReapedInBackground(cmd *exec.Cmd) (<-chan error, error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	return exited, nil
}

func killWithoutWaitingForExit(cmd *exec.Cmd) error {
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return errors.Join(errToolTimedOut, err)
	}
	return errToolTimedOut
}

func runForAtMost(cmd *exec.Cmd, limit time.Duration) error {
	exited, err := startReapedInBackground(cmd)
	if err != nil {
		return err
	}
	select {
	case err := <-exited:
		return err
	case <-time.After(limit):
		return killWithoutWaitingForExit(cmd)
	}
}
