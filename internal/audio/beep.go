//go:build darwin || linux

package audio

import (
	"time"

	"github.com/bezmoradi/t2/internal/boundedtool"
)

const wholeBeepLimit = 3 * time.Second

func PlayBeep(beepType string) {
	cmd := beepCommand(beepType)
	if err := cmd.Start(); err != nil {
		return
	}
	go func() { _ = cmd.Wait() }()
}

func PlayWholeBeep(beepType string) error {
	return boundedtool.RunForAtMost(beepCommand(beepType), wholeBeepLimit)
}
