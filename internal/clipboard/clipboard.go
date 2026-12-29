package clipboard

import "errors"

var (
	ErrCopiedOnly      = errors.New("copied to the clipboard; no keystroke was sent")
	ErrTextOnClipboard = errors.New("text is on the clipboard")
)
