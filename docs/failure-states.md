# Read failures and retries

A failed service read should say what could not be loaded, show the returned error,
and offer a read-only retry. `ReadFailure.svelte` supplies this shared panel. Its
button and Commands action use the effective `view.retry` binding, **Alt R** by
default. When several failed reads are visible, the action retries them together.
A retry does not save, launch, send terminal input, merge or restart anything.
Mutation failures retain their existing operation-specific error and controls.

Initial failures are unavailable data, not zero counts or empty successful lists.
A failed refresh may keep previously loaded information visible, with an explicit
stale-information explanation. Session detail and timeline keep their content
visible alongside the error. Successful retry removes the panel; keyboard focus
returns to the main view when the focused retry control disappears. Custom
bindings remain supported. Terminal input keeps its ordinary key handling; the
visible Retry button is also reachable with Tab.

## Coverage

The shared panel covers agent overview and project overview, Settings schema and
saved settings, key configuration, session lists/search/details/timeline/files,
terminal output, Activity, Analytics and waste analysis, Workspace and task Queue,
GitHub issues and local drafts, Teams and team roles, tool run history and automatic
routing, council routing/history, pipeline history, Memory notes/status/projects/
agent context/health/learning/sweep/graph/reader, and Library inventory/sync/document,
instruction matrix/shared source, skills, MCP connections, saved prompts and
correction suggestions.

The terminal output retry fetches output through the existing feed; it does not
reopen the terminal or resend input. Automatic routing retries only the routing
read, never the eventual agent launch. Read errors are kept separate from save,
launch, resume and other action errors so an unrelated read retry cannot silently
repeat an action.

The remaining intentionally silent fallbacks are documented at
their call sites:

- Optional directory autocomplete in Activity, task creation and tool runs can
  fail without preventing the manually editable path field from working.
- Session detail's optional Files count becomes unknown if its background read
  fails; opening Files shows the actual read error and retry.
- The graph's decorative Matrix artwork can fall back to its vector drawing.
- The advisory desktop focus notification cannot prevent editing when unavailable.
- Clipboard fallback paths preserve a selectable command or text when copying fails.

Feature-specific failure controls, including Health, previews, update /
build workflows, voice recording and permission previews, retain their focused
recovery actions. A read retry never substitutes for confirming those actions.

## Testing

`frontend/scripts/read-failures.browser.mjs` mounts the actual App and components
in isolated Vite, injects synthetic service failures, then makes those reads
succeed. It covers 24 rendered cases: Overview, Sessions, session detail, Activity,
Analytics, Memory notes, Memory graph, Library, Settings, Workspace, Queue, Issues,
Teams, Review, tool runs, council, pipelines, instruction matrix, shared source,
skills, MCP connections, saved prompts, corrections and terminal output. Each
case captures a screenshot, exercises keyboard retry and checks that no launch,
send, save or restart was called. It also checks custom retry binding, stale
session detail retained after refresh failure, and Enter-triggered retry focus.
Library and Workspace have narrow 600px / 160% screenshots and overflow checks.
These are fake-service browser checks, not live-provider or native-WebKit checks.

`frontend/scripts/read-retry.test.ts` verifies registration cleanup, multiple
visible failed reads, rejection isolation and concurrent retry deduplication.
Existing terminal feed tests cover retry, sequencing and dropped responses.
