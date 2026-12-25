package app

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"github.com/bezmoradi/t2/internal/audio"
	"github.com/bezmoradi/t2/internal/config"
)

const savedAudioName = "last-recording.wav"

type recordingKeeper struct {
	mu         sync.Mutex
	held       *recording
	unfinished []*recording
	inFile     []*recording
	leaving    bool
	sealed     bool
}

func (k *recordingKeeper) holdStarted(rec *recording) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.held = rec
}

func (k *recordingKeeper) holdSkipped() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.held = nil
}

func (k *recordingKeeper) track(rec *recording) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.held = nil
	k.unfinished = append(k.unfinished, rec)
	if k.leaving {
		k.saveLocked(k.unfinished...)
	}
}

func (k *recordingKeeper) saveAllBeforeLeaving() (anySaved bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.leaving = true
	return k.saveLocked(k.unfinished...)
}

func (k *recordingKeeper) sayWhereSaved(rec *recording) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.sayWhereSavedLocked(rec)
}

func (k *recordingKeeper) sayWhereUnfinishedSaved() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.sayWhereSavedLocked(k.unfinished...)
}

func (k *recordingKeeper) sayWhereSavedLocked(recs ...*recording) {
	if slices.ContainsFunc(recs, func(r *recording) bool { return slices.Contains(k.inFile, r) }) {
		printSavedPath()
	}
}

func (k *recordingKeeper) stayAfterAll() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.leaving = false
}

func (k *recordingKeeper) saveAllOnTheWayOut() (anySaved bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.leaving = true
	recs := slices.Clone(k.unfinished)
	if k.held != nil && k.held.duration() >= quickPressThreshold {
		recs = append(recs, k.held)
	}
	anySaved = k.saveLocked(recs...)
	k.sealed = true
	return anySaved
}

func (k *recordingKeeper) allowNoMoreChanges() {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.sealed = true
}

func (k *recordingKeeper) failed(rec *recording) {
	k.mu.Lock()
	defer k.mu.Unlock()
	saveAlreadyTried := k.leaving
	if !saveAlreadyTried {
		k.forgetLocked(rec)
		k.saveLocked(rec)
	}
	k.sayWhereSavedLocked(rec)
}

func (k *recordingKeeper) delivered(rec *recording) { k.settle(rec, true) }

func (k *recordingKeeper) shownToUser(rec *recording) { k.settle(rec, false) }

func (k *recordingKeeper) settle(rec *recording, deleteEarlierFailure bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.forgetLocked(rec)
	switch {
	case k.leaving && len(k.unfinished) > 0:
		k.saveLocked(k.unfinished...)
	case k.leaving || deleteEarlierFailure:
		k.deleteLocked()
	}
}

func (k *recordingKeeper) forgetLocked(rec *recording) {
	k.unfinished = slices.DeleteFunc(k.unfinished, func(r *recording) bool { return r == rec })
}

func (k *recordingKeeper) saveLocked(recs ...*recording) (saved bool) {
	var pcm []byte
	for _, rec := range recs {
		pcm = append(pcm, rec.audio()...)
	}
	if k.sealed || len(pcm) == 0 {
		return false
	}
	path, err := savedAudioPath()
	if err == nil {
		err = audio.WriteWAV(path, pcm)
	}
	if err != nil {
		fmt.Printf("   (could not save audio: %v)\n", err)
		return false
	}
	k.inFile = slices.Clone(recs)
	return true
}

func (k *recordingKeeper) deleteLocked() {
	if k.sealed {
		return
	}
	path, err := savedAudioPath()
	if err == nil {
		err = os.Remove(path)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fmt.Printf("   (could not remove the saved recording: %v)\n", err)
		return
	}
	k.inFile = nil
}

func savedAudioPath() (string, error) {
	dir, err := config.EnsureConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, savedAudioName), nil
}

func printSavedPath() {
	if path, err := savedAudioPath(); err == nil {
		fmt.Printf("   Audio saved to %s (kept until the next successful transcription)\n", path)
	}
}
