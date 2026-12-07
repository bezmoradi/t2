package clipboard

import "errors"

var ErrCopiedOnly = errors.New("copied to the clipboard; no keystroke was sent")
