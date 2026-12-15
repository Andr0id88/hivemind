// Run CI fixtures sequentially. Only the build caches and browser installation are shared.
import { execFileSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { homedir, tmpdir } from 'node:os';
import { join } from 'node:path';

const go = JSON.parse(execFileSync('go', ['env', '-json', 'GOCACHE', 'GOMODCACHE'], { encoding: 'utf8' }));
const cache = process.env.XDG_CACHE_HOME || join(homedir(), '.cache');
const root = mkdtempSync(join(tmpdir(), 'hivemind-browser-'));
try {
  const env = {
    ...process.env,
    ...go,
    PLAYWRIGHT_BROWSERS_PATH: process.env.PLAYWRIGHT_BROWSERS_PATH || join(cache, 'ms-playwright'),
    HIVEMIND_TMUX_SOCKET: 'browser-fixture',
  };
  delete env.TMUX;
  delete env.TMUX_PANE;
  for (const key of [
    'HOME',
    'TMPDIR',
    'XDG_CONFIG_HOME',
    'XDG_DATA_HOME',
    'XDG_CACHE_HOME',
    'XDG_STATE_HOME',
    'XDG_RUNTIME_DIR',
    'TMUX_TMPDIR',
  ]) {
    env[key] = join(root, key);
    mkdirSync(env[key], { mode: 0o700 });
  }
  const fixtures = {
    startup: null,
    'hive-cables': null,
    'hive-wordmark': 'HIVE_REVIEW_DIR',
    'hive-wordmark-depth': 'HIVE_REVIEW_DIR',
    previews: 'PREVIEW_REVIEW_DIR',
    'previews-filter': 'PREVIEW_REVIEW_DIR',
    'preview-source': 'DOCUMENT_REVIEW_DIR',
    'preview-image': 'PREVIEW_REVIEW_DIR',
    'settings-commands': 'SETTINGS_REVIEW_DIR',
    'session-live': 'SESSION_REVIEW_DIR',
    'sessions-hub': 'SESSIONS_REVIEW_DIR',
    'overview-hub': 'OVERVIEW_REVIEW_DIR',
    sidebar: 'SIDEBAR_REVIEW_DIR',
    'new-terminal': 'NEW_TERMINAL_REVIEW_DIR',
    'navigation-menu': 'NAVIGATION_REVIEW_DIR',
    'terminal-context-navigation': 'CONTEXT_NAV_REVIEW_DIR',
    'bug-hunt': 'HUNT_REVIEW_DIR',
    transcripts: 'TRANSCRIPT_REVIEW_DIR',
    workbench: 'WORKBENCH_REVIEW_DIR',
    'recovery-browser': 'RECOVERY_SCREENSHOTS',
    'read-failures': 'FAILURE_REVIEW_DIR',
  };
  for (const [test, dir] of Object.entries(fixtures)) {
    const file = test === 'recovery-browser' ? test + '.mjs' : test + '.browser.mjs';
    if (test === 'sidebar') env.SIDEBAR_OVERVIEW_REVIEW = '1';
    if (dir) {
      env[dir] = join(root, test);
      mkdirSync(env[dir]);
    }
    console.log('Running', test);
    execFileSync(process.execPath, ['scripts/' + file], { env, stdio: 'inherit' });
  }
} finally {
  rmSync(root, { recursive: true, force: true });
}
