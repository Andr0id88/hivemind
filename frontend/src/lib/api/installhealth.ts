import { service } from './rpc';

export interface InstallHealthItem {
  id: string; label: string; status: 'ok' | 'warn' | 'error' | 'missing' | 'optional' | 'unknown';
  detail: string; action: string; path?: string; updatedAt?: string;
}
export interface InstallHealthReport {
  checkedAt: string; initialSetup: boolean; lastScan?: string; items: InstallHealthItem[];
}
const H = service('InstallHealthService');
export const health = { get: (): Promise<InstallHealthReport> => H('Get') };
