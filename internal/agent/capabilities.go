package agent

// Capability is one generic feature an agent can have in Hivemind. The
// completeness test (internal/completeness) requires every registered agent
// to either implement each one or be declared in Unsupported.
type Capability string

const (
	CapLaunch       Capability = "launch"       // opened in a terminal
	CapResume       Capability = "resume"       // a saved conversation resumed
	CapHeadless     Capability = "headless"     // read-only runs: council, review, pipelines, proposals
	CapHistory      Capability = "history"      // sessions read for Sessions and Overview
	CapLive         Capability = "live"         // its running processes recognised
	CapContext      Capability = "context"      // context window read from its transcript
	CapQuota        Capability = "quota"        // where its limits are read from
	CapModels       Capability = "models"       // its default model and catalog
	CapInstructions Capability = "instructions" // instruction files credited to it
	CapSkills       Capability = "skills"       // its skill directories
	CapMCP          Capability = "mcp"          // MCP servers copied into its configuration
	CapApprovals    Capability = "approvals"    // its permission configuration inspected
	CapTimeline     Capability = "timeline"     // a session's steps
	CapTakeover     Capability = "takeover"     // a session summarised for another agent
	CapExport       Capability = "export"       // a full session exported
	CapDigest       Capability = "digest"       // a session digested by the brain sweep
	CapFormat       Capability = "format"       // format diagnostics for its session files
	CapBundle       Capability = "bundle"       // named in a knowledge bundle's adapter metadata
	CapSettings     Capability = "settings"     // offered as the default agent in Settings
)

// Capabilities is every capability, in the order the completeness test
// reports them.
var Capabilities = []Capability{CapLaunch, CapResume, CapHeadless, CapHistory, CapLive, CapContext, CapQuota, CapModels,
	CapInstructions, CapSkills, CapMCP, CapApprovals, CapTimeline, CapTakeover, CapExport, CapDigest, CapFormat,
	CapBundle, CapSettings}

// Unsupported declares what an agent cannot do, with the reason the UI shows
// in plain words. An agent missing a capability that is not declared here
// fails the completeness test.
var Unsupported = map[string]map[Capability]string{
	"gemini": {
		CapHeadless: HeadlessUnavailableGemini,
		CapQuota:    QuotaUnavailableGemini,
	},
	"opencode": {
		CapQuota: QuotaUnavailableOpencode,
	},
}

// HeadlessUnavailableGemini is why Antigravity has no headless run: agy
// rejects MCP servers in --settings, so they cannot be turned off per run and
// a read-only run cannot be promised (decided 2026-11-15).
const HeadlessUnavailableGemini = "Gemini cannot be limited to read-only runs (its MCP servers cannot be turned off per run)"

// QuotaUnavailableGemini is why Gemini shows no limits: agy keeps no quota
// or limit reading in its local files (checked with agy 1.5.9), so there is
// nothing to show but its usage.
const QuotaUnavailableGemini = "Gemini does not report limits locally"

// QuotaUnavailableOpencode is why opencode shows no limits: its database
// keeps token counts per message but no quota or limit reading (its v2
// tables as observed with opencode 2.5.0).
const QuotaUnavailableOpencode = "opencode does not report limits locally"

// Why is the reason an agent is declared without a capability, "" when it is
// not declared.
func Why(id string, c Capability) string { return Unsupported[id][c] }
