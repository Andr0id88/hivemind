package services

import (
	"errors"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/skills"
)

func skillRoots() skills.Roots { return skills.RootsOf(agent.ConfigHomes()) }

// Skills lists every agent's skills.
func (s *ConfigService) Skills() []skills.Skill { return skills.Read(skillRoots()) }

// CopySkill copies one of an agent's skills to another agent's personal
// skills directory, never over an existing one.
// The source is named by its directory too, so the copy is exactly the one
// the dialog showed when an agent has two skills of one name.
func (s *ConfigService) CopySkill(agent, name, dir, target string) (string, error) {
	r := skillRoots()
	for _, x := range skills.Read(r) {
		if x.Agent == agent && x.Name == name && x.Dir == dir && !x.System {
			return skills.Copy(r, x, target)
		}
	}
	return "", errors.New("no such skill")
}
