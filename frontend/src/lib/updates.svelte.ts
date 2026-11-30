import { hasRestartBlockers } from './restart-blockers.svelte';
import { errText } from './api/rpc';
import { updateService as U, updateBusy, type UpdateStatus } from './api/update';

/** One shared update state for the sidebar and Settings. The service owns persistence. */
class Updates {
  status = $state<UpdateStatus | null>(null);
  error = $state('');
  request = $state('');
  restartAfterUpdate = $state(false);
  restartNote = $state('');
  private readers = 0;
  private timer: ReturnType<typeof setInterval> | undefined;
  private fetching = false;
  private reading: Promise<void> | null = null;
  private lastStatus = 0;
  private lastBackground = 0;

  connect(): () => void {
    if (++this.readers === 1) {
      void this.refresh().then(() => this.background());
      this.timer = setInterval(() => {
        const now = Date.now();
        if (this.request || updateBusy(this.status?.phase) || now - this.lastStatus >= 60_000) void this.refresh();
        if (!this.request && !updateBusy(this.status?.phase) && now - this.lastBackground >= 300_000) void this.background();
      }, 1000);
    }
    return () => { if (--this.readers === 0) { clearInterval(this.timer); this.timer = undefined; } };
  }

  refresh(): Promise<void> {
    if (this.reading) return this.reading;
    this.fetching = true;
    this.reading = (async()=>{
      try {
        const status = await U<UpdateStatus>('Status');
        if (!status || !status.version) throw new Error('Update status is unavailable.');
        this.status = status;
        this.lastStatus = Date.now();
        this.error = '';
      } catch (e) { this.error = errText(e); }
    })().finally(()=>{
      this.fetching = false; this.reading = null;
      if (!this.request) void this.finishRestart();
    });
    return this.reading;
  }

  private async background(): Promise<void> {
    this.lastBackground = Date.now();
    // Failed background discovery stays quiet in the sidebar. Settings retains
    // the reason and retry; the service applies its persistent daily limit.
    try { await U('CheckBackground'); await this.refresh(); }
    catch (e) { this.error = errText(e); }
  }

  async act(method: 'Check' | 'StartUpdate' | 'StartReleaseUpdate' | 'Cancel' | 'Restart'): Promise<boolean> {
    if (this.request) return false;
    if (method === 'Cancel') this.keepOpen();
    this.request = method; this.error = '';
    try {
      if(method==='StartReleaseUpdate')await U(method,true);
      else await U(method);
      // A read begun before the command cannot confirm its outcome.
      if (this.reading) await this.reading;
      await this.refresh();
      return !this.error && !this.status?.error;
    }
    catch (e) { this.error = errText(e); return false; }
    finally { this.request = ''; void this.finishRestart(); }
  }
  keepOpen() { this.restartAfterUpdate = false; this.restartNote = ''; }

  /** Explicit combined action; ordinary downloads keep their manual restart. */
  async startAndRestart(replaceLocal = false): Promise<boolean> {
    if (this.request || updateBusy(this.status?.phase)) return false;
    this.restartNote = '';
    if (hasRestartBlockers()) {
      this.restartNote = 'Review your unsaved work before choosing Update & restart.';
      return false;
    }
    this.restartAfterUpdate = true;
    const ok = await this.act(replaceLocal?'StartReleaseUpdate':'StartUpdate');
    if (!ok) this.restartAfterUpdate = false;
    return ok;
  }

  private async finishRestart(): Promise<void> {
    if (!this.restartAfterUpdate || this.request || this.fetching) return;
    const status = this.status;
    if (this.error || status?.error || status?.partial || status?.phase === 'failed') {
      this.restartAfterUpdate = false;
      this.restartNote = 'Automatic restart stopped. Review the update error before continuing.';
      return;
    }
    if (!status?.pendingRestart || status.phase !== 'ready') return;
    // Clear intent before awaiting: a second poll must never restart twice.
    this.restartAfterUpdate = false;
    if (!status.canRestart) {
      this.restartNote = status.restartReason || 'Installed. Restart this server from its launcher.';
      return;
    }
    if (hasRestartBlockers()) {
      this.restartNote = 'Installed. Review your unsaved work before restarting.';
      return;
    }
    await this.act('Restart');
  }

}

export const updates = new Updates();
