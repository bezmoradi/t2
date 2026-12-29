package audio

import "os/exec"

const (
	startSound   = "/System/Library/Sounds/Tink.aiff"
	stopSound    = "/System/Library/Sounds/Pop.aiff"
	failureSound = "/System/Library/Sounds/Basso.aiff"
)

func PlayBeep(beepType string) {
	sound := startSound
	switch beepType {
	case "stop":
		sound = stopSound
	case "failure":
		sound = failureSound
	}

	cmd := exec.Command("afplay", sound)
	if err := cmd.Start(); err != nil {
		return
	}
	go func() { _ = cmd.Wait() }()
}
