//go:build darwin || linux

package boundedtool

import (
	"errors"
	"os"
	"os/exec"
	"time"
)

var ErrTimedOut = errors.New("did not finish in time")

func StartReapedInBackground(cmd *exec.Cmd) (<-chan error, error) {
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	return exited, nil
}

func KillWithoutWaitingForExit(cmd *exec.Cmd) error {
	if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return errors.Join(ErrTimedOut, err)
	}
	return ErrTimedOut
}

func RunForAtMost(cmd *exec.Cmd, limit time.Duration) error {
	exited, err := StartReapedInBackground(cmd)
	if err != nil {
		return err
	}
	select {
	case err := <-exited:
		return err
	case <-time.After(limit):
		return KillWithoutWaitingForExit(cmd)
	}
}
