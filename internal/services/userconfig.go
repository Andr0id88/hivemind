package services

import "github.com/Andr0id88/hivemind/internal/userconfig"

// UserConfigService hands the window the user's own config file, read fresh
// on every call so an edit applies on the next reload.
type UserConfigService struct{ path string }

func NewUserConfigService() *UserConfigService {
	return &UserConfigService{path: userconfig.DefaultPath()}
}

func (s *UserConfigService) Get() userconfig.Config { return userconfig.Load(s.path) }
