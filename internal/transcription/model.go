package transcription

import "time"

const (
	sherpaOnnx   = "sherpa-onnx"
	neuralEngine = "neural-engine"
)

type Model struct {
	engine       string
	paths        []string
	loadTimeout  time.Duration
	slowLoadNote string
}

type SherpaOnnxFiles struct {
	Library string
	Encoder string
	Decoder string
	Joiner  string
	Tokens  string
}

func SherpaOnnxModel(files SherpaOnnxFiles) Model {
	return Model{
		engine:      sherpaOnnx,
		paths:       []string{files.Library, files.Encoder, files.Decoder, files.Joiner, files.Tokens},
		loadTimeout: 2 * time.Minute,
	}
}

func NeuralEngineModel(folder string) Model {
	return Model{
		engine:       neuralEngine,
		paths:        []string{folder},
		loadTimeout:  10 * time.Minute,
		slowLoadNote: "macOS is preparing the speech model, which can take a minute or two the first time and after a macOS update. Wait for the line that says it's ready: anything you dictate before then is pasted only at that point.",
	}
}

func (m Model) SlowLoadNote() string { return m.slowLoadNote }

func (m Model) helperArgs() []string {
	return append([]string{HelperCommand, m.engine}, m.paths...)
}
