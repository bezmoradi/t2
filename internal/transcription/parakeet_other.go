//go:build linux || (darwin && (!cgo || !arm64))

package transcription

import "errors"

func NeuralEngineSupported() bool { return false }

func loadNeuralEngine(string) (recognizer, error) {
	return nil, errors.New("this t2 was built without the Neural Engine")
}
