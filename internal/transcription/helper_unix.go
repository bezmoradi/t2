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

	featureDimension   = 80
	maxThreads         = 4
	fullScale          = 32768
	shortestAudioBytes = bytesPerSecond / 2
)

func RunHelper(args []string) error {
	signal.Ignore(os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)

	files, err := filesFromHelperArgs(args)
	if err != nil {
		return err
	}
	replies := json.NewEncoder(os.NewFile(repliesFD, "replies"))

	r, err := loadRecognizer(files)
	if err != nil {
		return replies.Encode(helperReply{Error: err.Error()})
	}
	if err := replies.Encode(helperReply{}); err != nil {
		return err
	}
	for {
		pcm, err := readAudio(os.Stdin)
		t2HasExited := errors.Is(err, io.EOF)
		if t2HasExited {
			return nil
		}
		if err != nil {
			return err
		}
		if err := replies.Encode(helperReply{Text: r.transcribe(pcm)}); err != nil {
			return err
		}
	}
}

func filesFromHelperArgs(args []string) (Files, error) {
	if len(args) != len(Files{}.helperArgs())-1 {
		return Files{}, errors.New("the transcription helper is started by t2 itself, with the engine's and the model's files")
	}
	return Files{Library: args[0], Encoder: args[1], Decoder: args[2], Joiner: args[3], Tokens: args[4]}, nil
}

func readAudio(from io.Reader) ([]byte, error) {
	var size uint32
	if err := binary.Read(from, binary.LittleEndian, &size); err != nil {
		return nil, err
	}
	if size > LongestSegmentBytes {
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

type recognizer struct {
	handle uintptr

	createStream   func(recognizer uintptr) uintptr
	destroyStream  func(stream uintptr)
	acceptWaveform func(stream uintptr, sampleRate int32, samples *float32, count int32)
	decodeStream   func(recognizer, stream uintptr)
	result         func(stream uintptr) *offlineRecognizerResult
	destroyResult  func(result *offlineRecognizerResult)
}

func loadRecognizer(files Files) (*recognizer, error) {
	library, err := purego.Dlopen(files.Library, purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("loading %s: %w", files.Library, err)
	}

	r := &recognizer{}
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

func (r *recognizer) transcribe(pcm []byte) string {
	samples := floatSamples(pcm)
	stream := r.createStream(r.handle)
	defer r.destroyStream(stream)
	r.acceptWaveform(stream, audio.SampleRate, &samples[0], int32(len(samples)))
	r.decodeStream(r.handle, stream)
	result := r.result(stream)
	if result == nil {
		return ""
	}
	defer r.destroyResult(result)
	return goString(result.text)
}

func floatSamples(pcm []byte) []float32 {
	samples := make([]float32, max(len(pcm), shortestAudioBytes)/audio.BytesPerSample)
	for i := range len(pcm) / audio.BytesPerSample {
		samples[i] = float32(int16(binary.LittleEndian.Uint16(pcm[i*audio.BytesPerSample:]))) / fullScale
	}
	return samples
}
