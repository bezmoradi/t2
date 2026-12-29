//go:build darwin || linux

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/bezmoradi/t2/internal/app"
	"github.com/bezmoradi/t2/internal/audio"
	"github.com/bezmoradi/t2/internal/hotkeys"
	"github.com/bezmoradi/t2/internal/speechfiles"
	"github.com/bezmoradi/t2/internal/transcription"
)

const (
	startupArg       = "with-startup-pipe"
	startupFD        = 3
	startupReplySize = 4096
	startupTimeout   = 12 * time.Second
	detachedFolder   = "/"
)

type startupReply struct {
	Warnings []string `json:"warnings,omitempty"`
	Error    string   `json:"error,omitempty"`
}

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
	cmd.Dir = detachedFolder
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	cmd.ExtraFiles = []*os.File{writer}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not launch t2: %w", err)
	}
	defer func() { _ = cmd.Process.Release() }()
	writer.Close()

	var reply startupReply
	err = json.NewDecoder(io.LimitReader(reader, startupReplySize)).Decode(&reply)
	switch {
	case err == nil && reply.Error != "":
		return fmt.Errorf("could not start t2: %s", transcription.Sanitize(reply.Error))
	case err == nil:
		for _, why := range reply.Warnings {
			fmt.Printf("⚠️  %s\n", transcription.Sanitize(why))
		}
		return nil
	case errors.Is(err, io.EOF):
		err = errors.New("the background process exited without confirming startup")
	}
	if killErr := cmd.Process.Kill(); killErr != nil && !errors.Is(killErr, os.ErrProcessDone) {
		err = errors.Join(err, fmt.Errorf("could not cancel startup: %w", killErr))
	}
	return fmt.Errorf("could not start t2: %w; try t2 --foreground for diagnostics", err)
}

func runDetached() (err error) {
	var ready func([]string) error
	launcherIsWaiting := false
	defer func() {
		if err != nil && !launcherIsWaiting {
			err = errors.Join(err, audio.PlayWholeBeep("failure"))
		}
	}()
	if len(os.Args) == 3 && os.Args[2] == startupArg {
		startup := os.NewFile(startupFD, "startup pipe")
		syscall.CloseOnExec(startupFD)
		defer startup.Close()
		launcherIsWaiting = true
		defer func() {
			if err != nil && launcherIsWaiting {
				_ = json.NewEncoder(startup).Encode(startupReply{Error: err.Error()})
			}
		}()
		ready = func(warnings []string) error {
			err := json.NewEncoder(startup).Encode(startupReply{Warnings: warnings})
			startup.Close()
			launcherIsWaiting = false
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
