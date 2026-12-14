import { service, errText } from "./api/rpc";
import { terminals } from "./terminals.svelte";
import { project } from "./project.svelte";
import { nav } from "./nav.svelte";
import { settings } from "./settings.svelte";

const R = service("RecoveryService");
export interface RecoveryItem {
  id: string; kind: string; title: string; dir: string; conversation: string;
  pane?: string; window: number; index: number; status: string; available: boolean; problem?: string;
  /** The label of the explicit "continue the latest conversation in this
   * folder" action, offered when the conversation id is not known for certain. */
  continueLatest?: string;
}
export interface RecoveryUI { project: string; active: string; tabs: string[] | null }
export interface RecoveryState {
  revision: string; saved: string; ui: RecoveryUI; items: RecoveryItem[];
  problem: string; decided: boolean; invalid: boolean;
}
export interface RecoveredTab { id: string; title: string; dir: string; kind: string; savedTab: string }
interface Result { state: RecoveryState; tabs: RecoveredTab[]; ui: RecoveryUI }
class Recovery {
  state = $state<RecoveryState | null>(null);
  open = $state(false);
  busy = $state(false);
  error = $state("");
  ready = $state(false);
  private read = 0;
  private pollError = $state("");
  get problem() { return this.error || this.pollError || this.state?.problem; }
  async refresh() {
    const read = ++this.read;
    const state = await R<RecoveryState>("State");
    if (this.read === read) {
      this.state = state;
      this.pollError = "";
    }
  }
  private async adoptCurrent() {
    const current = await R<Result>("Current");
    terminals.recover(current.tabs, current.ui);
    project.dir = current.ui.project || "";
    this.ready = true;
  }
  async poll() {
    if (!this.ready || this.busy || this.open) return;
    const request = this.refresh();
    const read = this.read;
    try { await request; }
    catch (e) {
      if (read === this.read && !this.open && !this.busy) {
        this.pollError = `Workspace status unavailable. ${errText(e)}`;
      }
    }
  }
  async init() {
    try {
      await this.refresh();
      await settings.ready;
      if (this.state?.decided) {
        await this.adoptCurrent();
        return;
      }
      if (!this.state?.items.length && !this.state?.ui.project && !this.state?.problem) { await this.fresh(); return; }
      const mode = settings.get<string>("startup.recovery", "ask");
      if (mode === "fresh") { await this.fresh(); return; }
      this.open = true;
      if (mode === "automatic" && !this.state?.invalid && !this.state?.problem) {
        await this.resume(this.state?.items.filter(i => i.available).map(i => i.id) ?? []);
      }
    } catch (e) { this.error = errText(e); this.open = true; }
  }
  async show() {
    if (this.busy) return;
    this.open = true;
    this.busy = true;
    try {
      await this.refresh();
      // A reload can fail after the backend has already restored its tabs.
      // Read those tabs on retry without launching any replacements.
      if (!this.ready && this.state?.decided) await this.adoptCurrent();
      this.error = "";
    } catch (e) { this.error = errText(e); }
    finally { this.busy = false; }
  }
  dismiss() { if (this.state && !this.state.decided) { void this.fresh(); } else { this.open = false; } }
  async fresh() {
    if (!this.state || this.busy) return;
    this.busy = true; this.error = "";
    try {
      this.state = await R<RecoveryState>("Fresh", this.state.revision);
      this.ready = true; this.open = false;
    } catch (e) { this.error = errText(e); this.open = true; }
    finally { this.busy = false; }
  }
  async resume(ids: string[]) {
    if (!this.state || this.busy) return;
    this.busy = true; this.error = "";
    try { this.restored(await R<Result>("Resume", ids, this.state.revision)); }
    catch (e) { this.error = errText(e); await this.refresh().catch(() => {}); }
    finally { this.busy = false; }
  }
  /** The user's explicit choice for one item without a certain conversation
   * id: start its agent on the latest conversation in the saved folder. */
  async continueLatest(id: string) {
    if (!this.state || this.busy) return;
    this.busy = true; this.error = "";
    try { this.restored(await R<Result>("ContinueLatest", id, this.state.revision)); }
    catch (e) { this.error = errText(e); await this.refresh().catch(() => {}); }
    finally { this.busy = false; }
  }
  private restored(result: Result) {
    this.state = result.state;
    terminals.recover(result.tabs, result.ui);
    project.dir = result.ui.project || "";
    this.ready = true;
    if (result.tabs.length) nav.view = "terminals";
    this.open = !!result.state.items.length || !!result.state.problem;
  }
  async remove(id: string) {
    if (!this.state || this.busy) return;
    this.busy = true; this.error = "";
    try { this.state = await R<RecoveryState>("Remove", id, this.state.revision); }
    catch (e) { this.error = errText(e); await this.refresh().catch(() => {}); }
    finally { this.busy = false; }
  }
  async remember(ui: RecoveryUI) {
    if (!this.ready || this.busy || this.open) return;
    try { await R("Remember", ui); }
    catch (e) { this.error = `Workspace could not be saved: ${errText(e)}`; }
  }
}
export const recovery = new Recovery();
