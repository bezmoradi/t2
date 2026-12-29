package app

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/bezmoradi/t2/internal/audio"
	"github.com/bezmoradi/t2/internal/clipboard"
	"github.com/bezmoradi/t2/internal/hotkeys"
	"github.com/bezmoradi/t2/internal/speechfiles"
	"github.com/bezmoradi/t2/internal/transcription"
)

const (
	quickPressThreshold = 400 * time.Millisecond
	shortcutMaxHold     = 3 * time.Second
	shutdownWait        = 15 * time.Second

	restartLimit  = 3
	restartWindow = time.Hour
	restartGrace  = 10 * time.Second

	keysUpTimeout      = hotkeys.MaxHold
	keysUpPollInterval = 20 * time.Millisecond
	wedgePollInterval  = 200 * time.Millisecond

	slowLoad = 5 * time.Second
)

type Daemon struct {
	recorder   *audio.Recorder
	hotkeys    *hotkeys.Manager
	sink       *audioSink
	engine     *transcription.Engine
	model      transcription.Model
	verbose    bool
	background bool

	activeHold *recording
	recordings recordingKeeper

	finishMu       sync.Mutex
	lastFinishDone chan struct{}

	restartRequested chan struct{}
	listenEnd        chan struct{}
}

func NewDaemon(model transcription.Model, verbose, background bool) *Daemon {
	engine := transcription.NewEngine(model)
	d := &Daemon{
		engine:           engine,
		model:            model,
		sink:             newAudioSink(engine),
		verbose:          verbose,
		background:       background,
		restartRequested: make(chan struct{}, 1),
		listenEnd:        make(chan struct{}),
	}
	d.recorder = audio.NewRecorder(d.sink.write)
	d.hotkeys = hotkeys.NewManager(d)
	return d
}

func (d *Daemon) loadEngine() {
	started := time.Now()
	explainWait := time.AfterFunc(slowLoad, func() {
		if note := d.model.SlowLoadNote(); note != "" {
			fmt.Printf("⏳ %s\n\n", note)
		}
	})
	err := d.engine.Load()
	waitWasExplained := !explainWait.Stop() && d.model.SlowLoadNote() != ""
	if err != nil {
		fmt.Printf("❌ %s\n", errText(err))
		d.soundFailure()
		folder, err := speechfiles.Folder()
		if err != nil {
			fmt.Printf("   Failed to find the speech model's folder: %v\n\n", err)
			return
		}
		fmt.Printf("   If its files are damaged, delete %s and run: %s\n\n", folder, speechfiles.DownloadCommand)
		return
	}
	if waitWasExplained {
		fmt.Printf("✅ The speech model is ready: hold %s to dictate\n\n", hotkeys.Display)
	}
	d.logf("speech model loaded in %v", time.Since(started).Round(time.Millisecond))
}

func (d *Daemon) Run(lock *os.File, ready func(warnings []string) error) error {
	var warnings []string
	for _, why := range []string{audio.Limitation(), clipboard.Limitation()} {
		if why != "" {
			warnings = append(warnings, why)
		}
	}
	printWarnings := func() {
		for _, why := range warnings {
			fmt.Printf("⚠️  %s\n", why)
		}
	}

	if err := d.hotkeys.Start(); err != nil {
		printWarnings()
		return fmt.Errorf("failed to start hotkey: %w", err)
	}

	defer d.hotkeys.Stop()

	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)
	startedWithNohup := signal.Ignored(syscall.SIGHUP)
	if !startedWithNohup {
		signal.Notify(signals, syscall.SIGHUP)
	}
	defer signal.Stop(signals)
	failedPrintsDoNotEndT2 := make(chan os.Signal, 1)
	signal.Notify(failedPrintsDoNotEndT2, syscall.SIGPIPE)

	control, err := listenForStop()
	if err != nil {
		return fmt.Errorf("failed to open the stop socket: %w", err)
	}
	finishedCleanly := true
	defer func() {
		waiting := control.close()
		lock.Close()
		answerStops(waiting, finishedCleanly)
	}()
	if ready != nil {
		told := warnings
		if why := d.hotkeys.Limitation(); why != "" {
			told = append([]string{why}, warnings...)
		}
		if err := ready(told); err != nil {
			return err
		}
	}

	fmt.Println("🎤 T2 - Voice-to-Text Daemon Started")
	fmt.Printf("📋 Hold %s to record, release to transcribe & paste\n", hotkeys.Display)
	if src := d.hotkeys.Source(); src != "" {
		fmt.Printf("⌨️  Reading the keys through %s\n", src)
	}
	printWarnings()
	fmt.Println("🛑 Press Ctrl+C to exit")
	fmt.Println()

	go d.loadEngine()

	go func() {
		defer close(d.listenEnd)
		d.hotkeys.Listen()
	}()

	keyboardLost := d.waitForShutdown(signals, control.stopRequested)
	fmt.Println("\n🛑 Shutting down...")

	cleaned := make(chan struct{})
	go func() {
		d.Cleanup()
		close(cleaned)
	}()
	select {
	case <-cleaned:
	case <-signals:
		fmt.Println("🛑 Exiting without waiting")
		d.recordings.saveAllOnTheWayOut()
		finishedCleanly = false
	}
	d.recordings.allowNoMoreChanges()

	return keyboardLost
}

func (d *Daemon) waitForShutdown(signals <-chan os.Signal, stopRequested <-chan struct{}) (keyboardLost error) {
	for {
		select {
		case <-stopRequested:
			return nil
		case <-signals:
			return nil
		case err := <-d.hotkeys.Lost():
			return err
		case <-d.restartRequested:
			select {
			case <-stopRequested:
				return nil
			case <-signals:
				return nil
			case err := <-d.hotkeys.Lost():
				return err
			default:
				d.restartProcess()
			}
		}
	}
}

func (d *Daemon) Cleanup() {
	d.recordings.saveAllBeforeLeaving()

	stillListening := false
	d.hotkeys.Stop()
	select {
	case <-d.listenEnd:
	case <-time.After(shutdownWait):
		stillListening = true
	}

	if !stillListening {
		d.saveHoldInterruptedByShutdown()
	}

	if !d.waitIdle(shutdownWait) {
		fmt.Println("⚠️  Gave up waiting for a recording that was still being finished")
		d.recordings.sayWhereUnfinishedSaved()
	}
	d.recorder.Stop()
}

func (d *Daemon) saveHoldInterruptedByShutdown() {
	rec := d.activeHold
	if rec == nil {
		return
	}
	d.activeHold = nil

	outcome := d.recorder.Stop()
	rec.abandon()
	if rec.duration() < quickPressThreshold || outcome.Chunks == 0 {
		d.recordings.holdSkipped()
		return
	}

	fmt.Println("🛑 A recording was in progress")
	d.recordings.track(rec)
	d.recordings.sayWhereSaved(rec)
}

func (d *Daemon) OnPress() {
	if d.activeHold != nil {
		return
	}

	if audio.Wedged() {
		d.restartOnceIdle()
		return
	}

	audio.PlayBeep("start")

	rec := d.sink.start()
	if err := d.recorder.Start(); err != nil {
		rec.abandon()
		fmt.Printf("❌ Could not start recording: %v\n", err)
		if errors.Is(err, audio.ErrWedged) {
			d.requestRestart()
			return
		}
		d.soundFailure()
		fmt.Println("   Check that this terminal has Microphone permission.")
		fmt.Println()
		return
	}

	d.activeHold = rec
	d.recordings.holdStarted(rec)
}

func (d *Daemon) restartOnceIdle() {
	d.waitIdle(shutdownWait)
	d.requestRestart()
}

func (d *Daemon) OnRelease(rel hotkeys.Release) {
	rec := d.activeHold
	if rec == nil {
		return
	}
	d.activeHold = nil

	audio.PlayBeep("stop")
	outcome := d.recorder.Stop()
	if worthTranscribing(rel, outcome) {
		rec.endCapture()
	} else {
		rec.abandon()
	}
	if worthTranscribing(rel, outcome) || cancelledLate(rel) {
		d.recordings.track(rec)
	} else {
		d.recordings.holdSkipped()
	}

	d.runInOrder(func() { d.finish(rec, rel, outcome) })
}

func worthTranscribing(rel hotkeys.Release, outcome audio.Outcome) bool {
	return !rel.CancelledByOtherKey && rel.HeldFor >= quickPressThreshold && heardSpeech(outcome)
}

func cancelledLate(rel hotkeys.Release) bool {
	return rel.CancelledByOtherKey && rel.HeldFor >= shortcutMaxHold
}

func heardSpeech(outcome audio.Outcome) bool {
	return outcome.Chunks > 0 && outcome.MaxRMS >= audio.SilenceThreshold
}

func (d *Daemon) finish(rec *recording, rel hotkeys.Release, outcome audio.Outcome) {
	d.conclude(rec, rel, outcome)
	fmt.Println()

	if outcome.Wedged {
		d.restartUnlessRecovered()
	}
}

func (d *Daemon) conclude(rec *recording, rel hotkeys.Release, outcome audio.Outcome) {
	if rel.CappedAtMaxHold {
		fmt.Printf("⏱  Hold reached the %v limit - recording stopped. Release the keys, then press again to continue.\n", hotkeys.MaxHold)
	}

	switch {
	case rel.CancelledByOtherKey:
		if !cancelledLate(rel) {
			fmt.Println("⌨️  Shortcut detected - skipped")
			return
		}
		fmt.Printf("⌨️  Another key was pressed %v into the recording - stopped without transcribing\n", rel.HeldFor.Round(100*time.Millisecond))
		d.keepFailed(rec)
		return

	case rel.HeldFor < quickPressThreshold:
		fmt.Printf("⚡ Quick press (%v) - skipped\n", rel.HeldFor.Round(time.Millisecond))
		return

	case outcome.Chunks == 0:
		fmt.Printf("❌ The microphone delivered no audio - check the input device in %s\n", audio.SoundSettings())
		d.soundFailure()
		return

	case !heardSpeech(outcome):
		fmt.Printf("🔇 No speech detected - skipped (level %.0f, threshold %.0f)\n",
			outcome.MaxRMS, audio.SilenceThreshold)
		d.soundFailure()
		return
	}

	started := time.Now()
	text, err := rec.transcript()
	d.logf("held %v, %d chunks, %d overflow(s), waited %v for the transcript",
		rel.HeldFor.Round(time.Millisecond), outcome.Chunks, outcome.Overflows,
		time.Since(started).Round(time.Millisecond))

	d.report(rec, text, err, outcome, rel.CappedAtMaxHold)
}

func (d *Daemon) report(rec *recording, text string, transcribeErr error, outcome audio.Outcome, capped bool) {
	resultSound := "failure"
	defer func() {
		if d.background && resultSound != "" {
			audio.PlayBeep(resultSound)
		}
	}()

	if text == "" {
		if transcribeErr != nil {
			fmt.Println("❌ The recording could not be transcribed")
			fmt.Printf("   %s\n", errText(transcribeErr))
		} else {
			fmt.Println("❌ No words were recognized")
		}
		d.keepFailed(rec)
		return
	}

	complete := transcribeErr == nil && outcome.Err == nil && outcome.Overflows == 0
	keysStillHeld := capped || !d.waitKeysUp()
	if keysStillHeld {
		copyErr := clipboard.CopyText(text)
		if copyErr != nil {
			fmt.Printf("❌ Copy failed: %v\n", copyErr)
		} else if capped {
			fmt.Printf("📋 Copied to the clipboard - release the keys, then press %s to paste\n", clipboard.PasteKeys)
		} else {
			fmt.Printf("📋 Copied to the clipboard - the keys were still held, so it was not pasted. Press %s to paste\n", clipboard.PasteKeys)
		}
		_, printErr := fmt.Printf("   %s\n", text)
		if copyErr == nil && complete && !hotkeys.SessionEnded() {
			resultSound = "copied"
		}
		d.settlePrintedTranscript(rec, copyErr, transcribeErr, printErr, outcome)
		return
	}

	delivered := "Pasted"
	err := clipboard.PasteOnce(text, d.pasteTrace())
	sessionEnded := hotkeys.SessionEnded()
	if err == nil && sessionEnded {
		err = errors.New("the session ended, so the text may not have arrived")
	}
	if err != nil {
		if !errors.Is(err, clipboard.ErrCopiedOnly) || sessionEnded {
			fmt.Printf("❌ Paste failed: %v\n", err)
			_, printErr := fmt.Printf("   Transcript: %s\n", text)
			d.settlePrintedTranscript(rec, err, transcribeErr, printErr, outcome)
			return
		}
		delivered = "Copied"
	}

	switch {
	case transcribeErr != nil:
		fmt.Printf("⚠️  %s, but the transcription stopped partway - text is incomplete\n", delivered)
		fmt.Printf("   %s\n", errText(transcribeErr))
		d.keepFailed(rec)
	case outcome.Err != nil:
		fmt.Printf("⚠️  %s, but recording stopped early - text may be incomplete\n", delivered)
		fmt.Printf("   %s\n", errText(outcome.Err))
		d.keepFailed(rec)
	case outcome.Overflows > 0:
		fmt.Printf("⚠️  %s, but %d audio chunk(s) were dropped - text may have gaps\n", delivered, outcome.Overflows)
		d.recordings.shownToUser(rec)
	case delivered == "Copied":
		fmt.Printf("📋 Copied to the clipboard - press %s to paste\n", clipboard.PasteKeys)
		d.recordings.delivered(rec)
		resultSound = "copied"
	default:
		fmt.Println("✅ Pasted to active application")
		d.recordings.delivered(rec)
		resultSound = ""
	}

	fmt.Printf("   %s\n", text)
}

func (d *Daemon) settlePrintedTranscript(rec *recording, deliveryErr, transcribeErr, printErr error, outcome audio.Outcome) {
	switch {
	case transcribeErr != nil:
		fmt.Println("⚠️  The transcription stopped partway - text is incomplete")
		fmt.Printf("   %s\n", errText(transcribeErr))
		d.keepFailed(rec)
		return
	case outcome.Err != nil:
		fmt.Println("⚠️  Recording stopped early - text may be incomplete")
		fmt.Printf("   %s\n", errText(outcome.Err))
		d.keepFailed(rec)
		return
	}

	if outcome.Overflows > 0 {
		fmt.Printf("⚠️  %d audio chunk(s) were dropped - text may have gaps\n", outcome.Overflows)
	}

	sessionEnded := hotkeys.SessionEnded()
	copied := deliveryErr == nil || errors.Is(deliveryErr, clipboard.ErrTextOnClipboard)
	onClipboard := copied && !sessionEnded
	readableInTerminal := !d.background && printErr == nil && !sessionEnded
	if !onClipboard && !readableInTerminal {
		d.keepFailed(rec)
		return
	}
	d.recordings.shownToUser(rec)
}

func (d *Daemon) keepFailed(rec *recording) {
	if hotkeys.SessionEnded() {
		d.recordings.saveAllBeforeLeaving()
	}
	d.recordings.failed(rec)
}

func (d *Daemon) soundFailure() {
	if d.background {
		audio.PlayBeep("failure")
	}
}

func (d *Daemon) waitKeysUp() (releasedInTime bool) {
	deadline := time.Now().Add(keysUpTimeout)
	for hotkeys.HotkeyMayBeDown() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(keysUpPollInterval)
	}
	return true
}

func errText(err error) string {
	return transcription.Sanitize(err.Error())
}

func (d *Daemon) runInOrder(fn func()) {
	d.finishMu.Lock()
	previousDone := d.lastFinishDone
	done := make(chan struct{})
	d.lastFinishDone = done
	d.finishMu.Unlock()

	go func() {
		defer close(done)
		if previousDone != nil {
			<-previousDone
		}
		fn()
	}()
}

func (d *Daemon) waitIdle(timeout time.Duration) (idleInTime bool) {
	d.finishMu.Lock()
	last := d.lastFinishDone
	d.finishMu.Unlock()

	if last == nil {
		return true
	}
	select {
	case <-last:
		return true
	case <-time.After(timeout):
		return false
	}
}

func (d *Daemon) restartUnlessRecovered() {
	fmt.Printf("⚠️  The microphone did not shut down (%s hang). Restarting t2 in %v unless it recovers...\n", audio.Backend(), restartGrace)
	fmt.Println()

	go func() {
		deadline := time.Now().Add(restartGrace)
		for time.Now().Before(deadline) {
			if !audio.Wedged() {
				fmt.Println("✅ The microphone shut down after all - no restart needed")
				fmt.Println()
				return
			}
			time.Sleep(wedgePollInterval)
		}
		d.restartOnceIdle()
	}()
}

func (d *Daemon) requestRestart() {
	select {
	case d.restartRequested <- struct{}{}:
	default:
	}
}

const restartTimesEnv = "T2_RESTART_TIMES"

func (d *Daemon) restartProcess() {
	now := time.Now()
	recent := recentRestarts(os.Getenv(restartTimesEnv), now)

	if len(recent) >= restartLimit {
		fmt.Printf("❌ The audio layer deadlocked again - %d restarts in the last hour, so not restarting automatically any more.\n", len(recent))
		d.soundFailure()
		fmt.Println("   Please restart t2 by hand, and report this if it keeps happening.")
		fmt.Println()
		return
	}

	if err := recordRestartForNextImage(append(recent, now.Unix())); err != nil {
		fmt.Printf("❌ Automatic restart skipped: %v\n", err)
		d.soundFailure()
		fmt.Println("   Please restart t2 by hand.")
		fmt.Println()
		return
	}

	fmt.Printf("🔁 The audio layer hung inside %s. Restarting t2 automatically...\n", audio.Backend())
	fmt.Println()

	if d.recordings.saveAllBeforeLeaving() {
		fmt.Println("💾 A recording was still being finished")
		printSavedPath()
		fmt.Println()
	}
	defer d.recordings.stayAfterAll()

	exe, err := os.Executable()
	if err == nil {
		err = syscall.Exec(exe, os.Args, os.Environ())
	}

	fmt.Printf("❌ Automatic restart failed: %v\n", err)
	d.soundFailure()
	fmt.Println("   Please restart t2 by hand.")
	fmt.Println()
}

func recordRestartForNextImage(unixTimes []int64) error {
	fields := make([]string, len(unixTimes))
	for i, t := range unixTimes {
		fields[i] = strconv.FormatInt(t, 10)
	}
	return os.Setenv(restartTimesEnv, strings.Join(fields, ","))
}

func recentRestarts(commaSeparatedUnixTimes string, now time.Time) []int64 {
	var recent []int64
	for field := range strings.SplitSeq(commaSeparatedUnixTimes, ",") {
		t, err := strconv.ParseInt(strings.TrimSpace(field), 10, 64)
		if err != nil {
			continue
		}
		if now.Sub(time.Unix(t, 0)) <= restartWindow {
			recent = append(recent, t)
		}
	}
	return recent
}

func (d *Daemon) logf(format string, args ...any) {
	if !d.verbose {
		return
	}
	fmt.Printf("   [v] "+format+"\n", args...)
}

func (d *Daemon) pasteTrace() func(string) {
	if !d.verbose {
		return nil
	}
	return func(line string) { d.logf("paste: %s", transcription.Sanitize(line)) }
}
