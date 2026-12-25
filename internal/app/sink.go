package app

import (
	"strings"
	"sync"
	"time"

	"github.com/bezmoradi/t2/internal/audio"
)

type transcriber interface {
	Transcribe(pcm []byte) (string, error)
	LongestSegmentBytes() int
	NextSegmentBytes(pcm []byte) int
}

type audioSink struct {
	engine transcriber

	mu     sync.Mutex
	active *recording
}

type recording struct {
	mu               sync.Mutex
	captured         []byte
	transcribedBytes int
	texts            []string
	err              error
	captureEnded     bool
	abandoned        bool

	wakeTranscriber chan struct{}
	transcriberDone chan struct{}
}

func newAudioSink(engine transcriber) *audioSink { return &audioSink{engine: engine} }

func (a *audioSink) start() *recording {
	r := &recording{
		wakeTranscriber: make(chan struct{}, 1),
		transcriberDone: make(chan struct{}),
	}

	a.mu.Lock()
	a.active = r
	a.mu.Unlock()

	go r.transcribeUntilEnded(a.engine)
	return r
}

func (a *audioSink) activeRecording() *recording {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.active
}

func (a *audioSink) write(pcm []byte) {
	r := a.activeRecording()
	if r == nil {
		return
	}

	r.mu.Lock()
	r.captured = append(r.captured, pcm...)
	r.mu.Unlock()

	r.wake()
}

func (r *recording) endCapture() {
	r.mu.Lock()
	r.captureEnded = true
	r.mu.Unlock()
	r.wake()
}

func (r *recording) transcript() (text string, err error) {
	<-r.transcriberDone

	r.mu.Lock()
	defer r.mu.Unlock()
	return strings.Join(r.texts, " "), r.err
}

func (r *recording) abandon() {
	r.mu.Lock()
	r.abandoned = true
	r.mu.Unlock()
	r.wake()
}

func (r *recording) audio() []byte {
	r.mu.Lock()
	defer r.mu.Unlock()

	out := make([]byte, len(r.captured))
	copy(out, r.captured)
	return out
}

func (r *recording) duration() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	samples := len(r.captured) / audio.BytesPerSample
	return time.Duration(samples) * time.Second / audio.SampleRate
}

func (r *recording) wake() {
	select {
	case r.wakeTranscriber <- struct{}{}:
	default:
	}
}

func (r *recording) endedLocked() bool {
	allTranscribed := r.captureEnded && r.transcribedBytes == len(r.captured)
	return r.abandoned || r.err != nil || allTranscribed
}

func (r *recording) segmentReadyLocked(longestBytes int) bool {
	return r.captureEnded || len(r.captured)-r.transcribedBytes > longestBytes
}

func (r *recording) transcribeUntilEnded(engine transcriber) {
	defer close(r.transcriberDone)

	for {
		r.mu.Lock()
		for !r.endedLocked() && !r.segmentReadyLocked(engine.LongestSegmentBytes()) {
			r.mu.Unlock()
			<-r.wakeTranscriber
			r.mu.Lock()
		}
		if r.endedLocked() {
			r.mu.Unlock()
			return
		}
		waiting := r.captured[r.transcribedBytes:]
		segment := waiting[:engine.NextSegmentBytes(waiting)]
		r.mu.Unlock()

		text, err := engine.Transcribe(segment)

		r.mu.Lock()
		r.err = err
		if err == nil {
			r.transcribedBytes += len(segment)
		}
		if text != "" {
			r.texts = append(r.texts, text)
		}
		r.mu.Unlock()
	}
}
