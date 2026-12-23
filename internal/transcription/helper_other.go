//go:build !darwin && !linux

package transcription

import "errors"

func RunHelper([]string) error {
	return errors.New("t2 transcribes on macOS and Linux only")
}
