#!/bin/sh
# Share build caches and installed browsers. Keep app, agent and tmux state
# private to this invocation, even when run inside a Hivemind terminal.
set -eu
GOCACHE=$(go env GOCACHE)
GOMODCACHE=$(go env GOMODCACHE)
npm_config_cache=$(npm config get cache)
export GOCACHE GOMODCACHE npm_config_cache
export PLAYWRIGHT_BROWSERS_PATH="${PLAYWRIGHT_BROWSERS_PATH:-${XDG_CACHE_HOME:-$HOME/.cache}/ms-playwright}"

profile=$(mktemp -d "${TMPDIR:-/tmp}/hive.XXXXXXXX")
trap 'rm -rf -- "$profile"' EXIT
trap 'exit 1' HUP INT TERM
unset TMUX TMUX_PANE NVIM CLAUDE_CONFIG_DIR CODEX_HOME COPILOT_HOME
unset OPENCODE_CONFIG OPENCODE_CONFIG_DIR OPENCODE_CONFIG_CONTENT
unset GIT_DIR GIT_INDEX_FILE GIT_WORK_TREE
export HOME="$profile/home" XDG_CONFIG_HOME="$profile/config" XDG_DATA_HOME="$profile/data"
export XDG_CACHE_HOME="$profile/cache" XDG_RUNTIME_DIR="$profile/run" XDG_STATE_HOME="$profile/state"
export TMUX_TMPDIR="$profile/t" HIVEMIND_TMUX_SOCKET=check
export GIT_CEILING_DIRECTORIES="${TMPDIR:-/tmp}${GIT_CEILING_DIRECTORIES:+:$GIT_CEILING_DIRECTORIES}"
mkdir -m 700 "$HOME" "$XDG_CONFIG_HOME" "$XDG_DATA_HOME" "$XDG_CACHE_HOME" \
  "$XDG_RUNTIME_DIR" "$XDG_STATE_HOME" "$TMUX_TMPDIR"

"$@"
