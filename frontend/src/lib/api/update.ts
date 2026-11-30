import { service } from './rpc';

export type UpdatePhase = 'idle' | 'checking' | 'downloading' | 'verifying' | 'installing' | 'ready' | 'failed' | 'restarting';
export interface UpdateStatus {
  version: string;
  revision: string;
  latest: string;
  url: string;
  newer: boolean;
  dev: boolean;
  installed: string;
  pendingRestart: boolean;
  phase: UpdatePhase;
  received: number;
  total: number;
  checkedAt: number;
  error: string;
  canRestart: boolean;
  canCancel: boolean;
  targets: string[];
  restartReason: string;
  replaced: string[];
  partial: boolean;
  recovery: string;
}

export const updateService = service('UpdateService');
export function updateBusy(phase?: UpdatePhase): boolean {
  return ['checking', 'downloading', 'verifying', 'installing', 'restarting'].includes(phase ?? '');
}

export function runningBuild(status: UpdateStatus): string {
  if (status.dev) return status.revision ? `Local build · ${status.revision.slice(0, 8)}` : 'Development build';
  return status.version || 'Version unavailable';
}

export function updateAction(status: UpdateStatus): string {
  if (status.phase === 'downloading') return 'Downloading update…';
  if (status.phase === 'verifying') return 'Verifying update…';
  if (status.phase === 'installing') return 'Installing update…';
  if (status.partial) return 'Update needs recovery';
  if (status.pendingRestart) return 'Restart to finish update';
  if (status.newer && !status.dev) return `Update available · ${status.latest}`;
  return '';
}
