package services

import (
	"github.com/Andr0id88/hivemind/internal/voice"
	"path/filepath"
)

type VoiceService struct {
	session voice.Session
	dir     string
}

func (s *VoiceService) Devices() ([]voice.Device, error) { return voice.Devices() }
func (s *VoiceService) Engine() voice.Engine             { return voice.EngineAt(s.dir) }
func (s *VoiceService) Start(device string, seconds int) (voice.State, error) {
	return s.session.Start(device, seconds)
}
func (s *VoiceService) Status(id string) (voice.State, error) { return s.session.Status(id) }
func (s *VoiceService) Stop(id string) (voice.State, error)   { return s.session.Stop(id) }
func (s *VoiceService) Clear(id string) error                 { return s.session.Clear(id) }
func (s *VoiceService) Play(id string) error                  { return s.session.Play(id) }
func (s *VoiceService) Transcribe(id, language string) error {
	return s.session.Transcribe(id, language, s.Engine())
}
func (s *VoiceService) ServiceShutdown() error { s.session.Close(); return nil }
func newVoiceService(data string) *VoiceService {
	return &VoiceService{dir: filepath.Join(data, "voice")}
}
