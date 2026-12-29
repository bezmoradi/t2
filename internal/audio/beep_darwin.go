package audio

import "os/exec"

const (
	startSound   = "/System/Library/Sounds/Tink.aiff"
	stopSound    = "/System/Library/Sounds/Pop.aiff"
	failureSound = "/System/Library/Sounds/Basso.aiff"
	copiedSound  = "/System/Library/Sounds/Glass.aiff"
)

func beepCommand(beepType string) *exec.Cmd {
	sound := startSound
	switch beepType {
	case "stop":
		sound = stopSound
	case "failure":
		sound = failureSound
	case "copied":
		sound = copiedSound
	}

	return exec.Command("afplay", sound)
}
