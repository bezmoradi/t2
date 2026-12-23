package transcription

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	HelperCommand = "transcription-helper"

	loadTimeout       = 2 * time.Minute
	transcribeTimeout = 2 * time.Minute

	stderrTailBytes = 512
)

type Files struct {
	Library string
	Encoder string
	Decoder string
	Joiner  string
	Tokens  string
}

func (f Files) helperArgs() []string {
	return []string{HelperCommand, f.Library, f.Encoder, f.Decoder, f.Joiner, f.Tokens}
}

type helperReply struct {
	Text  string `json:"text"`
	Error string `json:"error"`
}

type Engine struct {
	files Files

	mu     sync.Mutex
	helper *helper
}

func NewEngine(files Files) *Engine { return &Engine{files: files} }

func (e *Engine) Load() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, err := e.loadedHelper()
	return err
}

func (e *Engine) Transcribe(pcm []byte) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()

	h, err := e.loadedHelper()
	if err != nil {
		return "", err
	}
	reply, err := h.ask(pcm)
	if err != nil {
		e.helper = nil
		return "", err
	}
	if reply.Error != "" {
		return "", errors.New(reply.Error)
	}
	return strings.TrimSpace(Sanitize(reply.Text)), nil
}

func (e *Engine) loadedHelper() (*helper, error) {
	if e.helper != nil && !e.helper.hasExited() {
		return e.helper, nil
	}
	h, err := startHelper(e.files)
	if err != nil {
		return nil, err
	}
	loaded, err := h.reply(loadTimeout)
	if err != nil {
		return nil, fmt.Errorf("the speech engine did not start: %w", err)
	}
	if loaded.Error != "" {
		h.kill()
		return nil, fmt.Errorf("the speech engine did not start: %s", loaded.Error)
	}
	e.helper = h
	return h, nil
}

type helper struct {
	cmd     *exec.Cmd
	audio   io.WriteCloser
	replies chan helperReply
	exited  chan struct{}
	stderr  stderrTail
}

func startHelper(files Files) (*helper, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, fmt.Errorf("finding t2's own program: %w", err)
	}
	h := &helper{
		cmd:     exec.Command(self, files.helperArgs()...),
		replies: make(chan helperReply, 1),
		exited:  make(chan struct{}),
	}
	h.cmd.Stderr = &h.stderr
	if h.audio, err = h.cmd.StdinPipe(); err != nil {
		return nil, fmt.Errorf("starting the speech engine: %w", err)
	}
	replies, repliesInHelper, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("starting the speech engine: %w", err)
	}
	h.cmd.ExtraFiles = []*os.File{repliesInHelper}
	err = h.cmd.Start()
	repliesInHelper.Close()
	if err != nil {
		replies.Close()
		return nil, fmt.Errorf("starting the speech engine: %w", err)
	}
	go h.readReplies(replies)
	return h, nil
}

func (h *helper) readReplies(from io.ReadCloser) {
	defer close(h.exited)
	defer from.Close()

	decoder := json.NewDecoder(bufio.NewReader(from))
	for {
		var reply helperReply
		if err := decoder.Decode(&reply); err != nil {
			break
		}
		h.replies <- reply
	}
	h.audio.Close()
	_ = h.cmd.Wait()
}

func (h *helper) hasExited() bool {
	select {
	case <-h.exited:
		return true
	default:
		return false
	}
}

func (h *helper) kill() { _ = h.cmd.Process.Kill() }

func (h *helper) ask(pcm []byte) (helperReply, error) {
	wrote := make(chan error, 1)
	go func() { wrote <- writeAudio(h.audio, pcm) }()

	reply, err := h.reply(transcribeTimeout)
	if err != nil {
		return helperReply{}, err
	}
	if err := <-wrote; err != nil {
		h.kill()
		return helperReply{}, fmt.Errorf("sending the audio to the speech engine: %w", err)
	}
	return reply, nil
}

func (h *helper) reply(limit time.Duration) (helperReply, error) {
	select {
	case reply := <-h.replies:
		return reply, nil
	case <-h.exited:
		select {
		case reply := <-h.replies:
			return reply, nil
		default:
			return helperReply{}, fmt.Errorf("the speech engine stopped (%s)", h.whyExited())
		}
	case <-time.After(limit):
		h.kill()
		return helperReply{}, fmt.Errorf("the speech engine gave no answer within %v", limit)
	}
}

func (h *helper) whyExited() string {
	if tail := h.stderr.lastLine(); tail != "" {
		return h.cmd.ProcessState.String() + ": " + tail
	}
	return h.cmd.ProcessState.String()
}

func writeAudio(to io.Writer, pcm []byte) error {
	if err := binary.Write(to, binary.LittleEndian, uint32(len(pcm))); err != nil {
		return err
	}
	_, err := to.Write(pcm)
	return err
}

type stderrTail struct {
	mu  sync.Mutex
	buf []byte
}

func (t *stderrTail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, b...)
	if excess := len(t.buf) - stderrTailBytes; excess > 0 {
		t.buf = t.buf[excess:]
	}
	return len(b), nil
}

func (t *stderrTail) lastLine() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(string(t.buf)), "\n")
	return Sanitize(lines[len(lines)-1])
}
