// Isolate production xterm from the system clipboard, tmux and providers.
const tab = { id: 'restored', savedTab: 'fixture', title: 'Fixture shell', dir: '/fixture', kind: 'shell' };
const defaults = Object.fromEntries(
  Object.entries({
    'startup.view': 'terminals',
    'sidebar.mode': 'pinned',
    'terminal.background': 'none',
  }).map(([k, value]) => [k, { value, source: 'ui' }]),
);

export async function restoredTerminal(page, { twoTabs = false, output = '', keys = {}, settings = {} } = {}) {
  const values = { ...defaults, ...settings };
  const payload = Buffer.from(output).toString('base64');
  const errors = [],
    sent = [],
    loaded = new Set();
  const failures = new Set();
  let closes = 0,
    pasted = 0;
  const sizes = [];
  page.on('pageerror', (e) => errors.push(e.message));
  page.on('response', (r) => {
    if (r.url().endsWith('.js')) loaded.add(new URL(r.url()).pathname);
  });
  await page.route('**/wails/custom.js', (r) => r.fulfill({ contentType: 'text/javascript', body: '' }));
  await page.route('**/wails/runtime', async (r) => {
    const { methodName = '', args = [] } = r.request().postDataJSON().args || {};
    const operation = methodName.split('.').slice(-2).join('.');
    if (operation === 'TerminalService.Close') closes++;
    if (operation === 'TerminalService.Resize') sizes.push(args.slice(1).join('x'));
    if (failures.delete(operation)) {
      return r.fulfill({ status: 500, body: operation + ' unavailable' });
    }
    const now = new Date().toISOString();
    let result = null;
    switch (operation) {
      case 'SettingsService.All':
        result = { values, problems: [], path: '/fixture/config' };
        break;
      case 'RecoveryService.State':
        result = { revision: 'fixture', items: [], decided: true, ui: { tabs: [] } };
        break;
      case 'RecoveryService.Current':
        result = {
          tabs: twoTabs ? [tab, { ...tab, id: 'second', savedTab: 'second', title: 'Second shell' }] : [tab],
          ui: { active: tab.savedTab, tabs: [tab.savedTab] },
        };
        break;
      case 'UserConfigService.Get':
        result = { keys, path: '/fixture/keys' };
        break;
      case 'PromptService.List':
        result = { prompts: [] };
        break;
      case 'OverviewService.Get':
        result = { agents: [], recent: [], daily: [], generatedAt: now };
        break;
      case 'BrainService.Status':
        result = { vault: '/fixture/memory', notes: 0, types: {}, indexes: [], mappings: [] };
        break;
      case 'BrainService.SweepStatus':
        result = {
          on: false,
          last: now,
          queued: 0,
          failed: 0,
          nothing: 0,
          done: 0,
          dropped: 0,
          droppedSessions: 0,
          dropReasons: {},
          running: 0,
          costUsd: 0,
          atRisk: 0,
          applied: 0,
          waiting: 0,
          lastError: '',
          otherSweeper: false,
        };
        break;
      case 'BrainService.SweepLog':
        result = { noGit: false, added: [], waiting: [], notWritten: [] };
        break;
      case 'BrainService.Graph':
        result = { nodes: [], edges: [], broken: [], root: '/fixture/memory' };
        break;
      case 'BoardService.Get':
        result = { items: [], started: false, concurrency: 2 };
        break;
      case 'PasteService.FromClipboard':
        result = { path: '/fixture/image-' + ++pasted + '.png' };
        break;
      case 'TerminalService.Send':
        sent.push(args);
        break;
      case 'TerminalService.Output':
        result = { entries: payload && !args[1] ? [{ seq: 1, data: payload }] : [], missed: false };
        break;
      case 'TerminalService.List':
      case 'SessionsService.ProjectFavourites':
      case 'InboxService.Get':
      case 'ConflictService.Find':
      case 'BrainService.Search':
      case 'SettingsService.Schema':
        result = [];
        break;
      case 'TerminalService.Open':
        errors.push('unexpected new terminal');
        break;
      case 'UpdateService.Status':
        result = { version: 'dev', phase: 'idle', targets: [], replaced: [] };
        break;
    }
    await r.fulfill({ contentType: 'application/json', body: JSON.stringify(result) });
  });
  return { tab, errors, sent, loaded, failures, sizes, get closes() { return closes; } };
}
