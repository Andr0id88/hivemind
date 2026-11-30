package services

import (
	"errors"

	"github.com/Andr0id88/hivemind/internal/agent"
	"github.com/Andr0id88/hivemind/internal/mcp"
)

func mcpHomes() mcp.Homes { return mcp.HomesOf(agent.ConfigHomes()) }

// MCPList is every agent's MCP servers, with secret values masked: the
// window never receives a credential.
type MCPList struct {
	Servers []mcp.Server `json:"servers"`
	Errors  []string     `json:"errors"`
}

func (s *ConfigService) MCPServers() MCPList {
	ss, errs := mcp.Read(mcpHomes())
	out := MCPList{Servers: make([]mcp.Server, 0, len(ss))}
	for _, x := range ss {
		out.Servers = append(out.Servers, x.Masked())
	}
	for _, e := range errs {
		out.Errors = append(out.Errors, e.Error())
	}
	return out
}

// PlanMCPCopy previews copying one server to another agent. The source is
// named, not sent, so its unmasked values stay in the backend.
func (s *ConfigService) PlanMCPCopy(agent, name, scope, target string) (mcp.Copy, error) {
	h := mcpHomes()
	ss, _ := mcp.Read(h)
	for _, x := range ss {
		if x.Agent == agent && x.Name == name && x.Scope == scope {
			return mcp.Plan(h, x, target)
		}
	}
	return mcp.Copy{}, errors.New("no such MCP server")
}

// ApplyMCPCopy writes a previewed copy.
func (s *ConfigService) ApplyMCPCopy(token string) error { return mcp.Apply(mcpHomes(), token) }
