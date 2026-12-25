//go:build darwin || linux

package transcription

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/ebitengine/purego"

	"github.com/bezmoradi/t2/internal/audio"
)

const (
	repliesFD = 3

	featureDimension = 80
	maxThreads       = 4
	fullScale        = 32768
	shortestSamples  = audio.SampleRate / 2
)

var errNotStartedByT2 = errors.New("the transcription helper is started by t2 itself, with the engine's name and the model's files")

func RunHelper(args []string) error {
	signal.Ignore(os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)

	if len(args) < 2 {
		return errNotStartedByT2
	}
	engine, paths := args[0], args[1:]
	replies := json.NewEncoder(os.NewFile(repliesFD, "replies"))

	r, err := loadRecognizer(engine, paths)
	if err != nil {
		return replies.Encode(helperReply{Error: err.Error()})
	}
	if err := replies.Encode(helperReply{}); err != nil {
		return err
	}
	for {
		pcm, err := readAudio(os.Stdin, limitsByEngine[engine].longestBytes())
		t2HasExited := errors.Is(err, io.EOF)
		if t2HasExited {
			return nil
		}
		if err != nil {
			return err
		}
		text, err := r.transcribe(pcm)
		reply := helperReply{Text: text}
		if err != nil {
			reply.Error = err.Error()
		}
		if err := replies.Encode(reply); err != nil {
			return err
		}
	}
}

type recognizer interface {
	transcribe(pcm []byte) (string, error)
}

func loadRecognizer(engine string, paths []string) (recognizer, error) {
	switch {
	case engine == neuralEngine && len(paths) == 1:
		return loadNeuralEngine(paths[0])
	case engine == sherpaOnnx && len(paths) == 5:
		return loadSherpaOnnx(SherpaOnnxFiles{Library: paths[0], Encoder: paths[1], Decoder: paths[2], Joiner: paths[3], Tokens: paths[4]})
	}
	return nil, errNotStartedByT2
}

func readAudio(from io.Reader, longestBytes int) ([]byte, error) {
	var size uint32
	if err := binary.Read(from, binary.LittleEndian, &size); err != nil {
		return nil, err
	}
	if int(size) > longestBytes {
		return nil, fmt.Errorf("%d bytes of audio is more than one segment", size)
	}
	pcm := make([]byte, size)
	_, err := io.ReadFull(from, pcm)
	return pcm, err
}

type cString *byte

func newCString(s string) cString {
	return &append([]byte(s), 0)[0]
}

func goString(s cString) string {
	if s == nil {
		return ""
	}
	length := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(s), length)) != 0 {
		length++
	}
	return string(unsafe.Slice((*byte)(s), length))
}

type (
	otherModels   [9]uintptr
	debugLogging  int32
	unusedOptions [512]byte
)

type offlineRecognizerConfig struct {
	sampleRate       int32
	featureDimension int32

	encoder cString
	decoder cString
	joiner  cString

	_ otherModels

	tokens     cString
	numThreads int32
	_          debugLogging
	provider   cString
	modelType  cString

	_ unusedOptions
}

type offlineRecognizerResult struct {
	text cString
}

type sherpaRecognizer struct {
	handle uintptr

	createStream   func(recognizer uintptr) uintptr
	destroyStream  func(stream uintptr)
	acceptWaveform func(stream uintptr, sampleRate int32, samples *float32, count int32)
	decodeStream   func(recognizer, stream uintptr)
	result         func(stream uintptr) *offlineRecognizerResult
	destroyResult  func(result *offlineRecognizerResult)
}

func loadSherpaOnnx(files SherpaOnnxFiles) (recognizer, error) {
	library, err := purego.Dlopen(files.Library, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("loading %s: %w", files.Library, err)
	}

	r := &sherpaRecognizer{}
	var createRecognizer func(*offlineRecognizerConfig) uintptr
	for name, function := range map[string]any{
		"SherpaOnnxCreateOfflineRecognizer":        &createRecognizer,
		"SherpaOnnxCreateOfflineStream":            &r.createStream,
		"SherpaOnnxDestroyOfflineStream":           &r.destroyStream,
		"SherpaOnnxAcceptWaveformOffline":          &r.acceptWaveform,
		"SherpaOnnxDecodeOfflineStream":            &r.decodeStream,
		"SherpaOnnxGetOfflineStreamResult":         &r.result,
		"SherpaOnnxDestroyOfflineRecognizerResult": &r.destroyResult,
	} {
		symbol, err := purego.Dlsym(library, name)
		if err != nil {
			return nil, fmt.Errorf("%s has no %s: %w", files.Library, name, err)
		}
		purego.RegisterFunc(function, symbol)
	}

	config := &offlineRecognizerConfig{
		sampleRate:       audio.SampleRate,
		featureDimension: featureDimension,
		encoder:          newCString(files.Encoder),
		decoder:          newCString(files.Decoder),
		joiner:           newCString(files.Joiner),
		tokens:           newCString(files.Tokens),
		numThreads:       int32(min(runtime.NumCPU(), maxThreads)),
		provider:         newCString("cpu"),
		modelType:        newCString("nemo_transducer"),
	}
	r.handle = createRecognizer(config)
	runtime.KeepAlive(config)
	if r.handle == 0 {
		return nil, errors.New("the engine refused the speech model")
	}
	return r, nil
}

func (r *sherpaRecognizer) transcribe(pcm []byte) (string, error) {
	samples := floatSamples(pcm, shortestSamples)
	stream := r.createStream(r.handle)
	if stream == 0 {
		return "", errors.New("the speech engine took no audio")
	}
	defer r.destroyStream(stream)
	r.acceptWaveform(stream, audio.SampleRate, &samples[0], int32(len(samples)))
	r.decodeStream(r.handle, stream)
	result := r.result(stream)
	if result == nil {
		return "", errors.New("the speech engine gave no result")
	}
	defer r.destroyResult(result)
	return goString(result.text), nil
}

func floatSamples(pcm []byte, shortest int) []float32 {
	samples := make([]float32, max(len(pcm)/audio.BytesPerSample, shortest))
	for i := range len(pcm) / audio.BytesPerSample {
		samples[i] = float32(int16(binary.LittleEndian.Uint16(pcm[i*audio.BytesPerSample:]))) / fullScale
	}
	return samples
}
