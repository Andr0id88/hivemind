// Package voice records and transcribes locally using Linux audio and whisper.cpp.
// Audio is bounded in memory; only transcription creates a private temporary WAV.
package voice

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const rate = 16000
const maxSeconds = 120

type Device struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Muted     bool   `json:"muted"`
	Available bool   `json:"available"`
}

func ParseDevices(data []byte) ([]Device, error) {
	var sources []struct {
		Name        string            `json:"name"`
		Description string            `json:"description"`
		Mute        bool              `json:"mute"`
		ActivePort  string            `json:"active_port"`
		Properties  map[string]string `json:"properties"`
		Ports       []struct {
			Name         string `json:"name"`
			Availability string `json:"availability"`
		} `json:"ports"`
	}
	if err := json.Unmarshal(data, &sources); err != nil {
		return nil, err
	}
	out := []Device{}
	for _, s := range sources {
		if s.Name == "" || strings.HasSuffix(s.Name, ".monitor") || s.Properties["device.class"] == "monitor" {
			continue
		}
		d := Device{ID: s.Name, Name: s.Description, Muted: s.Mute, Available: true}
		if d.Name == "" {
			d.Name = s.Name
		}
		for _, p := range s.Ports {
			if p.Name == s.ActivePort && p.Availability == "not available" {
				d.Available = false
			}
		}
		out = append(out, d)
	}
	return out, nil
}

func Devices() ([]Device, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	b, err := exec.CommandContext(ctx, "pactl", "--format=json", "list", "sources").Output()
	if err != nil {
		return nil, fmt.Errorf("could not read Linux input devices; check that PipeWire/PulseAudio and pactl are available: %w", err)
	}
	return ParseDevices(b)
}

type Engine struct {
	Binary       string `json:"binary"`
	Model        string `json:"model"`
	Ready        bool   `json:"ready"`
	CaptureReady bool   `json:"captureReady"`
}

func EngineAt(dir string) Engine {
	e := Engine{Binary: filepath.Join(dir, "whisper-cli"), Model: filepath.Join(dir, "ggml-small-q5_1.bin")}
	b, err := os.Stat(e.Binary)
	e.Ready = err == nil && b.Mode().IsRegular() && b.Mode()&0111 != 0
	m, err := os.Stat(e.Model)
	e.Ready = e.Ready && err == nil && m.Mode().IsRegular() && m.Size() > 1<<20
	_, ff := exec.LookPath("ffmpeg")
	_, pa := exec.LookPath("pactl")
	e.CaptureReady = ff == nil && pa == nil
	return e
}

type State struct {
	ID           string  `json:"id"`
	Recording    bool    `json:"recording"`
	Transcribing bool    `json:"transcribing"`
	Playing      bool    `json:"playing"`
	Seconds      float64 `json:"seconds"`
	Level        int     `json:"level"`
	Peak         int     `json:"peak"`
	HasAudio     bool    `json:"hasAudio"`
	Transcript   string  `json:"transcript"`
	Error        string  `json:"error"`
}

type Session struct {
	mu      sync.Mutex
	st      State
	pcm     []byte
	cancel  context.CancelFunc
	done    chan struct{}
	touched time.Time
	closing bool
}

func (s *Session) Status(id string) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" || s.st.ID != id {
		return State{}, errors.New("the recording is no longer available; start a new one")
	}
	s.touched = time.Now()
	return s.st, nil
}

// Start validates a real input rather than accepting arbitrary FFmpeg input URLs.
func (s *Session) Start(device string, seconds int) (State, error) {
	if seconds < 1 || seconds > maxSeconds {
		return State{}, errors.New("record for between 1 and 120 seconds")
	}
	ds, err := Devices()
	if err != nil {
		return State{}, err
	}
	if device != "" {
		found := false
		for _, d := range ds {
			if d.ID == device && d.Available {
				found = true
				break
			}
		}
		if !found {
			return State{}, errors.New("the selected microphone is unavailable; refresh devices or choose System default")
		}
	} else {
		device = "default"
	}
	return s.startCommand(seconds, []string{"ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-f", "pulse", "-i", device, "-t", strconv.Itoa(seconds), "-ar", strconv.Itoa(rate), "-ac", "1", "-f", "s16le", "pipe:1"})
}

func (s *Session) startCommand(seconds int, argv []string) (State, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.cancel != nil {
		return State{}, errors.New("finish or cancel the current voice operation first")
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return State{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(seconds+5)*time.Second)
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	cmd.WaitDelay = 2 * time.Second
	log := &boundedLog{}
	cmd.Stdout = &pcmWriter{s: s}
	cmd.Stderr = log
	if err := cmd.Start(); err != nil {
		cancel()
		return s.st, err
	}
	s.st = State{ID: hex.EncodeToString(id), Recording: true}
	s.pcm = nil
	s.touched = time.Now()
	s.cancel = cancel
	s.done = make(chan struct{})
	done := s.done
	go func() {
		defer close(done)
		defer cancel()
		// Polling is also a lease. Closing/crashing a window stops capture within
		// ten seconds even when its cleanup RPC never reaches the backend.
		watchDone := make(chan struct{})
		go func() {
			defer close(watchDone)
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					s.mu.Lock()
					stale := time.Since(s.touched) > 10*time.Second
					s.mu.Unlock()
					if stale {
						cancel()
						return
					}
				}
			}
		}()
		err := cmd.Wait()
		cancelled := ctx.Err() != nil
		cancel()
		<-watchDone
		s.mu.Lock()
		defer s.mu.Unlock()
		s.cancel = nil
		s.st.Recording = false
		s.st.Level = 0
		s.pcm = s.pcm[:len(s.pcm)/2*2]
		s.st.HasAudio = len(s.pcm) >= rate/2
		if err != nil && !cancelled {
			s.st.Error = "Microphone recording failed: " + log.String()
		}
		// cmd.Wait has finished before releasing the operation gate.
		if !s.st.HasAudio && s.st.Error == "" {
			s.st.Error = "No audio was captured. Check the microphone and record a little longer."
		}
		go s.expire(s.st.ID)
	}()
	return s.st, nil
}

// Release abandoned audio after a crash or a failed cleanup call. An open
// recorder renews its lease through Status; no audio history is kept.
func (s *Session) expire(id string) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		s.mu.Lock()
		if s.st.ID != id || s.closing {
			s.mu.Unlock()
			return
		}
		if s.cancel == nil && time.Since(s.touched) > 30*time.Second {
			s.pcm = nil
			s.st = State{}
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
	}
}

type pcmWriter struct{ s *Session }

func (w *pcmWriter) Write(b []byte) (int, error) {
	w.s.mu.Lock()
	defer w.s.mu.Unlock()
	room := maxSeconds*rate*2 - len(w.s.pcm)
	if room > 0 {
		w.s.pcm = append(w.s.pcm, b[:min(room, len(b))]...)
	}
	w.s.st.Seconds = float64(len(w.s.pcm)) / float64(rate*2)
	var sum float64
	for i := 0; i+1 < len(b); i += 2 {
		v := float64(int16(binary.LittleEndian.Uint16(b[i:]))) / 32768
		sum += v * v
	}
	level := 0
	if len(b) > 1 {
		level = min(100, int(math.Sqrt(sum/float64(len(b)/2))*500))
	}
	w.s.st.Level = level
	w.s.st.Peak = max(w.s.st.Peak, level)
	return len(b), nil
}

// Stop cancels capture, playback, or inference, and waits until it is reaped.
func (s *Session) Stop(id string) (State, error) {
	s.mu.Lock()
	if s.st.ID != id || id == "" {
		s.mu.Unlock()
		return State{}, errors.New("recording has changed")
	}
	if s.cancel != nil {
		s.cancel()
	}
	done := s.done
	s.mu.Unlock()
	if done != nil {
		<-done
	}
	return s.Status(id)
}

func (s *Session) Clear(id string) error {
	if _, err := s.Stop(id); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.st.ID == id {
		s.pcm = nil
		s.st = State{}
	}
	return nil
}

func (s *Session) Close() {
	s.mu.Lock()
	s.closing = true
	id := s.st.ID
	s.mu.Unlock()
	if id != "" {
		_ = s.Clear(id)
	}
}

func (s *Session) Play(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.st.ID != id || !s.st.HasAudio {
		return errors.New("record a sample first")
	}
	if s.cancel != nil {
		return errors.New("finish the current voice operation first")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(s.st.Seconds+10)*time.Second)
	cmd := exec.CommandContext(ctx, "ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-f", "s16le", "-ar", strconv.Itoa(rate), "-ac", "1", "-i", "pipe:0", "-f", "pulse", "default")
	cmd.Stdin = bytes.NewReader(append([]byte(nil), s.pcm...))
	log := &boundedLog{}
	cmd.Stderr = log
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		cancel()
		return err
	}
	s.st.Playing = true
	s.st.Error = ""
	s.cancel = cancel
	s.done = make(chan struct{})
	done := s.done
	go func() {
		defer close(done)
		defer cancel()
		err := cmd.Wait()
		s.mu.Lock()
		defer s.mu.Unlock()
		s.st.Playing = false
		s.cancel = nil
		if err != nil && ctx.Err() == nil {
			s.st.Error = "Playback failed: " + log.String()
		}
	}()
	return nil
}

// languageCode is what whisper.cpp's -l takes: auto, or a language code
// (the same form as the voice.language setting).
var languageCode = regexp.MustCompile(`^(auto|[a-z]{2,3})$`)

func (s *Session) Transcribe(id, language string, e Engine) error {
	if !languageCode.MatchString(language) {
		return errors.New("choose a language, a whisper.cpp language code such as de, or automatic detection")
	}
	if !e.Ready {
		return errors.New("the local speech engine is not installed; see Local voice typing in Hivemind's docs/agent-development.md to set it up")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing || s.st.ID != id || !s.st.HasAudio {
		return errors.New("record speech first")
	}
	if s.cancel != nil {
		return errors.New("finish the current voice operation first")
	}
	if s.st.Peak < 1 {
		return errors.New("the recording is silent; check your microphone input volume and try again")
	}
	pcm := append([]byte(nil), s.pcm...)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	s.st.Transcribing = true
	s.st.Error = ""
	s.cancel = cancel
	s.done = make(chan struct{})
	done := s.done
	go func() {
		defer close(done)
		defer cancel()
		text, err := transcribe(ctx, pcm, language, e)
		s.mu.Lock()
		defer s.mu.Unlock()
		s.st.Transcribing = false
		s.cancel = nil
		if err != nil {
			if ctx.Err() != nil {
				s.st.Error = "Transcription cancelled. Your recording is still available."
			} else {
				s.st.Error = err.Error()
			}
		} else {
			s.st.Transcript = text
		}
	}()
	return nil
}

func transcribe(ctx context.Context, pcm []byte, language string, e Engine) (string, error) {
	dir, err := os.MkdirTemp("", "hivemind-voice-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	wav := filepath.Join(dir, "speech.wav")
	if err = os.WriteFile(wav, WAV(pcm), 0600); err != nil {
		return "", err
	}
	out := filepath.Join(dir, "transcript")
	cmd := exec.CommandContext(ctx, e.Binary, "-m", e.Model, "-f", wav, "-l", language, "-t", strconv.Itoa(min(8, runtime.NumCPU())), "-otxt", "-of", out, "-np", "-nt", "-sns", "-ng")
	log := &boundedLog{}
	cmd.Stdout = log
	cmd.Stderr = log
	cmd.WaitDelay = 2 * time.Second
	if err = cmd.Run(); err != nil {
		return "", fmt.Errorf("local transcription failed: %v: %s", err, log.String())
	}
	b, err := os.ReadFile(out + ".txt")
	if err != nil {
		return "", errors.New("the speech engine did not produce a transcript")
	}
	// Insertion is prose, never terminal control characters or automatic Enter.
	text := strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < 32 && r != '\n' && r != '\t' {
			return -1
		}
		if r == 127 {
			return -1
		}
		return r
	}, string(b))), " ")
	if text == "" {
		return "", errors.New("no speech was recognized; play the recording, then try again with a specific language")
	}
	return text, nil
}

func WAV(pcm []byte) []byte {
	pcm = pcm[:len(pcm)/2*2]
	b := make([]byte, 44+len(pcm))
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+len(pcm)))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1)
	binary.LittleEndian.PutUint16(b[22:], 1)
	binary.LittleEndian.PutUint32(b[24:], rate)
	binary.LittleEndian.PutUint32(b[28:], rate*2)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(len(pcm)))
	copy(b[44:], pcm)
	return b
}

type boundedLog struct {
	mu sync.Mutex
	b  []byte
}

func (l *boundedLog) Write(b []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.b = append(l.b, b...)
	if len(l.b) > 4096 {
		l.b = l.b[len(l.b)-4096:]
	}
	return len(b), nil
}
func (l *boundedLog) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.TrimSpace(string(l.b))
}
