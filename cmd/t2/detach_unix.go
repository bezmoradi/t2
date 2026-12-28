//go:build darwin || linux

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/bezmoradi/t2/internal/app"
	"github.com/bezmoradi/t2/internal/hotkeys"
	"github.com/bezmoradi/t2/internal/speechfiles"
	"github.com/bezmoradi/t2/internal/transcription"
)

const (
	startupArg       = "with-startup-pipe"
	startupFD        = 3
	startupReady     = "ready\n"
	startupError     = "error: "
	startupReplySize = 4096
	startupTimeout   = 12 * time.Second
)

func startDetached() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer reader.Close()
	defer writer.Close()
	if err := reader.SetReadDeadline(time.Now().Add(startupTimeout)); err != nil {
		return err
	}

	cmd := exec.Command(exe, detachedCommand, startupArg)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.ExtraFiles = []*os.File{writer}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not launch t2: %w", err)
	}
	defer func() { _ = cmd.Process.Release() }()
	writer.Close()

	reply, err := io.ReadAll(io.LimitReader(reader, startupReplySize))
	if err == nil {
		if string(reply) == startupReady {
			return nil
		}
		if reason, ok := strings.CutPrefix(string(reply), startupError); ok {
			return fmt.Errorf("could not start t2: %s", transcription.Sanitize(reason))
		}
		err = errors.New("the background process exited without confirming startup")
	}
	if killErr := cmd.Process.Kill(); killErr != nil && !errors.Is(killErr, os.ErrProcessDone) {
		err = errors.Join(err, fmt.Errorf("could not cancel startup: %w", killErr))
	}
	return fmt.Errorf("could not start t2: %w; try t2 --foreground for diagnostics", err)
}

func runDetached() (err error) {
	var ready func() error
	if len(os.Args) == 3 && os.Args[2] == startupArg {
		startup := os.NewFile(startupFD, "startup pipe")
		syscall.CloseOnExec(startupFD)
		defer startup.Close()
		defer func() {
			if err != nil {
				_, _ = io.WriteString(startup, startupError+err.Error())
			}
		}()
		ready = func() error {
			_, err := io.WriteString(startup, startupReady)
			startup.Close()
			return err
		}
		os.Args = os.Args[:2]
	} else if len(os.Args) != 2 {
		return errors.New("invalid background invocation")
	}

	if err := hotkeys.Supported(); err != nil {
		return err
	}
	lock, err := app.LockInstance()
	if err != nil {
		return err
	}
	defer lock.Close()
	_, model, installed, err := installedSpeech()
	if err != nil {
		return err
	}
	if !installed {
		return fmt.Errorf("the speech model isn't downloaded yet. Run: %s", speechfiles.DownloadCommand)
	}
	return app.NewDaemon(model, false, true).Run(lock, ready)
}
