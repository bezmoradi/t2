//go:build darwin && cgo && arm64

package transcription

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework CoreML -framework Foundation
#include <stdlib.h>
#include "parakeet_darwin.h"
*/
import "C"

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unsafe"

	"github.com/bezmoradi/t2/internal/audio"
)

const (
	vocabularyFile = "parakeet_vocab.json"
	wordStart      = "▁"

	mostTokens = 2048
)

type parakeet struct {
	handle     unsafe.Pointer
	vocabulary map[int32]string
}

func NeuralEngineSupported() bool { return bool(C.t2_neural_engine_supported()) }

func loadNeuralEngine(folder string) (recognizer, error) {
	vocabulary, err := readVocabulary(filepath.Join(folder, vocabularyFile))
	if err != nil {
		return nil, err
	}

	path := C.CString(folder)
	defer C.free(unsafe.Pointer(path))
	var message *C.char
	handle := C.t2_parakeet_load(path, &message)
	if handle == nil {
		return nil, fmt.Errorf("loading the speech model: %w", takeError(message))
	}
	p := &parakeet{handle: handle, vocabulary: vocabulary}
	if _, err := p.transcribe(nil); err != nil {
		return nil, fmt.Errorf("trying the speech model: %w", err)
	}
	return p, nil
}

func readVocabulary(path string) (map[int32]string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var pieceByID map[string]string
	if err := json.Unmarshal(content, &pieceByID); err != nil {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	vocabulary := make(map[int32]string, len(pieceByID))
	for id, piece := range pieceByID {
		number, err := strconv.ParseInt(id, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", path, err)
		}
		vocabulary[int32(number)] = piece
	}
	return vocabulary, nil
}

func (p *parakeet) transcribe(pcm []byte) (string, error) {
	samples := floatSamples(pcm, audio.SampleRate)
	tokens := make([]int32, mostTokens)
	var message *C.char
	found := C.t2_parakeet_transcribe(p.handle,
		(*C.float)(unsafe.Pointer(&samples[0])), C.int(len(samples)),
		(*C.int32_t)(unsafe.Pointer(&tokens[0])), C.int(len(tokens)), &message)
	if found < 0 {
		return "", takeError(message)
	}
	var text strings.Builder
	for _, token := range tokens[:found] {
		text.WriteString(p.vocabulary[token])
	}
	return strings.ReplaceAll(text.String(), wordStart, " "), nil
}

func takeError(message *C.char) error {
	defer C.free(unsafe.Pointer(message))
	return errors.New(C.GoString(message))
}
