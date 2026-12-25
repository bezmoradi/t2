package transcription

import (
	"encoding/binary"
	"math"

	"github.com/bezmoradi/t2/internal/audio"
)

const (
	bytesPerSecond = audio.SampleRate * audio.BytesPerSample

	pauseWindowBytes = bytesPerSecond / 5
	pauseStepBytes   = bytesPerSecond / 50
)

type segmentLimits struct {
	earliestCutSeconds  int
	latestCutSeconds    int
	shortestRestSeconds int
}

var limitsByEngine = map[string]segmentLimits{
	sherpaOnnx:   {earliestCutSeconds: 20, latestCutSeconds: 30},
	neuralEngine: {earliestCutSeconds: 8, latestCutSeconds: 14, shortestRestSeconds: 1},
}

func (l segmentLimits) longestBytes() int { return l.latestCutSeconds * bytesPerSecond }

func (l segmentLimits) nextBytes(pcm []byte) int {
	if len(pcm) <= l.longestBytes() {
		return len(pcm)
	}
	latest := min(l.longestBytes(), len(pcm)-l.shortestRestSeconds*bytesPerSecond)
	return quietestPoint(pcm, l.earliestCutSeconds*bytesPerSecond, latest)
}

func quietestPoint(pcm []byte, from, to int) int {
	quietest := to
	lowestEnergy := math.Inf(1)
	for start := from; start+pauseWindowBytes <= to; start += pauseStepBytes {
		if e := energy(pcm[start : start+pauseWindowBytes]); e < lowestEnergy {
			lowestEnergy = e
			quietest = start + pauseWindowBytes/2
		}
	}
	return quietest
}

func energy(pcm []byte) float64 {
	var sum float64
	for i := 0; i+audio.BytesPerSample <= len(pcm); i += audio.BytesPerSample {
		sample := float64(int16(binary.LittleEndian.Uint16(pcm[i:])))
		sum += sample * sample
	}
	return sum
}
