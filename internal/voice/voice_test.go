package voice

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDevicesExcludeMonitorsAndMarkDisconnectedPorts(t *testing.T) {
	ds, err := ParseDevices([]byte(`[{"name":"usb-mic","description":"Elgato","mute":true},{"name":"output.monitor"},{"name":"monitor","properties":{"device.class":"monitor"}},{"name":"jack","active_port":"mic","ports":[{"name":"mic","availability":"not available"}]}]`))
	if err != nil || len(ds) != 2 || ds[0].Name != "Elgato" || !ds[0].Muted || !ds[0].Available || ds[1].Available {
		t.Fatalf("wrong inputs: %+v %v", ds, err)
	}
	if _, err := ParseDevices([]byte(`broken`)); err == nil {
		t.Fatal("accepted malformed device response")
	}
}

func TestAudioBoundAndWAVHeader(t *testing.T) {
	s := &Session{}
	w := &pcmWriter{s: s}
	b := make([]byte, rate*2)
	for i := 0; i < len(b); i += 2 {
		binary.LittleEndian.PutUint16(b[i:], 10000)
	}
	for i := 0; i < maxSeconds+2; i++ {
		w.Write(b)
	}
	if len(s.pcm) != maxSeconds*rate*2 || s.st.Seconds != maxSeconds || s.st.Peak < 1 {
		t.Fatalf("unbounded or silent: %+v", s.st)
	}
	wav := WAV(s.pcm)
	if string(wav[:4]) != "RIFF" || string(wav[8:16]) != "WAVEfmt " || binary.LittleEndian.Uint32(wav[24:]) != rate || binary.LittleEndian.Uint32(wav[40:]) != uint32(len(s.pcm)) {
		t.Fatal("invalid WAV")
	}
}

func TestCaptureStopsAndRejectsStaleOwners(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	s := &Session{}
	defer s.Close()
	st, err := s.startCommand(3, []string{"ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-re", "-f", "lavfi", "-i", "sine=frequency=440", "-t", "3", "-ar", "16000", "-ac", "1", "-f", "s16le", "pipe:1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.startCommand(1, []string{"true"}); err == nil {
		t.Fatal("accepted concurrent operation")
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st, _ = s.Status(st.ID)
		if st.Seconds > .3 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	st, err = s.Stop(st.ID)
	if err != nil || st.Recording || !st.HasAudio || st.Peak < 1 || st.Error != "" {
		t.Fatalf("capture failed: %+v %v", st, err)
	}
	if err = s.Clear("stale-id"); err == nil {
		t.Fatal("stale caller cleared recording")
	}
	if err = s.Clear(st.ID); err != nil {
		t.Fatal(err)
	}
	if len(s.pcm) != 0 {
		t.Fatal("audio retained after clear")
	}
}

func TestTranscriptionPreservesNorwegianAndRemovesTemporaryAudio(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "whisper")
	record := filepath.Join(dir, "input-path")
	script := "#!/bin/sh\nwhile [ $# -gt 0 ]; do\ncase \"$1\" in -of) shift; out=$1;; -f) shift; printf '%s' \"$1\" > '" + record + "';; esac\nshift\ndone\nprintf 'Hei, vær så snill å åpne prosjektet.\\nNew line.\\033[31m' > \"$out.txt\"\n"
	if err := os.WriteFile(bin, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	s := &Session{st: State{ID: "test", HasAudio: true, Peak: 20}, pcm: make([]byte, rate*2)}
	defer s.Close()
	if err := s.Transcribe("test", "no", Engine{Ready: true, Binary: bin, Model: "model"}); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	done := s.done
	s.mu.Unlock()
	<-done
	st, _ := s.Status("test")
	if st.Transcribing || st.Error != "" || !strings.Contains(st.Transcript, "vær så snill å åpne") || strings.ContainsAny(st.Transcript, "\n\x1b") {
		t.Fatalf("wrong transcript: %+v", st)
	}
	path, _ := os.ReadFile(record)
	if _, err := os.Stat(string(path)); !os.IsNotExist(err) {
		t.Fatal("temporary audio retained", err)
	}
	if err := s.Transcribe("test", "--bad", Engine{Ready: true}); err == nil {
		t.Fatal("accepted language flag injection")
	}
}

// Explicit opt-in smoke test with synthetic speech and an installed local model.
func TestInstalledEngineSmoke(t *testing.T) {
	dir := os.Getenv("HIVEMIND_VOICE_TEST_ENGINE")
	if dir == "" {
		t.Skip("opt-in installed-engine check")
	}
	e := EngineAt(dir)
	if !e.Ready {
		t.Fatal("engine not ready")
	}
	for _, tc := range []struct{ lang, text, want string }{{"en", "Please open the project and run the tests.", "project"}, {"no", "Hei, dette er en test. Jeg vil skrive en melding på norsk.", "norsk"}} {
		t.Run(tc.lang, func(t *testing.T) {
			wav := filepath.Join(t.TempDir(), "speech.wav")
			if b, err := exec.Command("espeak-ng", "-v", tc.lang, "-s", "140", "-w", wav, tc.text).CombinedOutput(); err != nil {
				t.Fatalf("speech fixture: %s %v", b, err)
			}
			pcm, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-i", wav, "-ar", "16000", "-ac", "1", "-f", "s16le", "pipe:1").Output()
			if err != nil {
				t.Fatal(err)
			}
			s := &Session{st: State{ID: tc.lang, HasAudio: true, Peak: 20}, pcm: pcm}
			defer s.Close()
			start := time.Now()
			if err := s.Transcribe(tc.lang, tc.lang, e); err != nil {
				t.Fatal(err)
			}
			s.mu.Lock()
			done := s.done
			s.mu.Unlock()
			<-done
			st, _ := s.Status(tc.lang)
			t.Logf("%s in %s: %s", tc.lang, time.Since(start).Round(time.Millisecond), st.Transcript)
			if st.Error != "" || !strings.Contains(strings.ToLower(st.Transcript), tc.want) {
				t.Fatalf("recognition failed: %+v", st)
			}
		})
	}
}

// Real Linux capture/playback through a disposable virtual device. It never
// records a physical microphone or sends audio to the user's speakers.
func TestLinuxAudioLoopback(t *testing.T) {
	if os.Getenv("HIVEMIND_VOICE_AUDIO_TEST") != "1" {
		t.Skip("opt-in Linux audio test")
	}
	name := "hivemind_voice_test_" + strings.ReplaceAll(t.Name(), "/", "_")
	load := func(args ...string) string {
		t.Helper()
		b, err := exec.Command("pactl", append([]string{"load-module"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("virtual audio: %s %v", b, err)
		}
		id := strings.TrimSpace(string(b))
		t.Cleanup(func() { exec.Command("pactl", "unload-module", id).Run() })
		return id
	}
	load("module-null-sink", "sink_name="+name)
	load("module-remap-source", "master="+name+".monitor", "source_name="+name+"_input")
	t.Setenv("PULSE_SINK", name)
	s := &Session{}
	defer s.Close()
	st, err := s.Start(name+"_input", 3)
	if err != nil {
		t.Fatal(err)
	}
	tone := exec.Command("ffmpeg", "-nostdin", "-hide_banner", "-loglevel", "error", "-re", "-f", "lavfi", "-i", "sine=frequency=440", "-t", "3", "-f", "pulse", "voice-test")
	if err := tone.Start(); err != nil {
		t.Fatal(err)
	}
	defer tone.Wait()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		st, err = s.Status(st.ID)
		if err != nil {
			t.Fatal(err)
		}
		if !st.Recording {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if st.Recording || !st.HasAudio || st.Peak < 1 || st.Error != "" {
		t.Fatalf("Linux capture: %+v", st)
	}
	if err := s.Play(st.ID); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	done := s.done
	s.mu.Unlock()
	<-done
	st, err = s.Status(st.ID)
	if err != nil || st.Playing || st.Error != "" {
		t.Fatalf("Linux playback: %+v %v", st, err)
	}
	t.Logf("captured and played %.1f seconds; input peak %d%%", st.Seconds, st.Peak)
}

// Any whisper.cpp language code passes on to the engine; anything else,
// a flag included, is refused before it runs.
func TestTranscribeTakesAnyLanguageCode(t *testing.T) {
	s := &Session{}
	for _, lang := range []string{"auto", "en", "no", "de", "haw"} {
		if err := s.Transcribe("test", lang, Engine{}); err == nil || !strings.Contains(err.Error(), "not installed") {
			t.Errorf("%q: %v, want only the missing engine", lang, err)
		}
	}
	for _, lang := range []string{"", "EN", "en-US", "-l", "norwegian"} {
		if err := s.Transcribe("test", lang, Engine{}); err == nil || strings.Contains(err.Error(), "not installed") {
			t.Errorf("%q: %v, want the language refused", lang, err)
		}
	}
}
