// Which running agents need you, from the backend's inbox. The backend
// watches; this follows its "changed" event, with a slow poll as a net.
import { Events } from "@wailsio/runtime";
import { service, errText } from "./api/rpc";
import { settings } from "./settings.svelte";
import { getLiveDiscovery, jumpToPane, type LiveDiscoveryStatus, type Pane } from "./api/overview";
import { nav, openSession } from "./nav.svelte";
import { go } from "./keys/global";
import { terminals } from "./terminals.svelte";
import type {ContextSnapshot} from "./context-window";
import type { BgTask, Plan } from "./progress";
import { observeInbox } from "./pulses";
import { getBoard } from "./api/board";
import { failedWork } from "./failed-work";
import { needsOrder } from "./needs";
import {unlinkedTerminals,type UnlinkedTerminal} from './api/terminal-thumbnail';

export interface InboxItem {
  agent: string; session: string; project: string; title: string; pid: number; pane?: Pane;
  discovery?: "codex-daemon"; stale?: boolean;
  state: "working" | "idle" | "pending" | "permission" | "ready" | "failed"; tool?: string; since: string; exact: boolean; why: string; activity?: string;
  source?: "board"; boardID?: string; taskID?: string;
  context?: ContextSnapshot;
  background?: number; plan?: Plan; running?: BgTask[];
}

const I = service("InboxService");

class Inbox {
  all = $state<InboxItem[]>([]);
  loaded = $state(false);
  discovery = $state<LiveDiscoveryStatus | null>(null);
  terminals = $state<UnlinkedTerminal[]>([]);
  terminalError = $state('');
  private sessionError = $state("");
  private workError = $state("");
  failures = $state<InboxItem[]>([]);
  get error(): string { return [this.sessionError,this.workError].filter(Boolean).join("; "); }
  get attention(): InboxItem[] { return [...this.all,...this.failures]; }
  private acknowledged = $state<string[]>([]);
  private attentionKey(i: InboxItem) { return JSON.stringify([i.agent, i.session, i.state, i.since]); }
  isUnacknowledged(i: InboxItem): boolean { return !this.acknowledged.includes(this.attentionKey(i)); }
  get unacknowledged(): boolean { return this.waiting.some(i => this.isUnacknowledged(i)); }
  /** Seeing an alert stops its pulse; the waiting state and badge remain. */
  acknowledge(items: InboxItem[] = this.waiting) {
    const live = new Set(this.waiting.map(i => this.attentionKey(i)));
    this.acknowledged = [...new Set([...this.acknowledged.filter(k => live.has(k)), ...items.map(i => this.attentionKey(i))])];
  }

  get waiting(): InboxItem[] {
    return needsOrder(this.attention);
  }

  /** What a session is doing, in a few words: its activity, or its state. */
  line(i: InboxItem, ago: string): string {
    if (i.stale) return "Last known activity; discovery unavailable";
    if (i.state === "failed") return i.why;
    if (i.state === "idle") return `idle ${ago}`;
    if (i.state === "permission") return i.why;
    if (i.state === "ready") return "ready, no prompt yet";
    return i.activity || "working";
  }

  /** The running session an agent and id name, if any. */
  find(agent: string, session: string): InboxItem | undefined {
    return this.all.find((i) => i.agent === agent && i.session === session);
  }

  /** To the agent's pane when it runs in tmux; else to its session. The
   *  Overview's list and the sidebar's Needs you both go through here. */
  async show(i: InboxItem) {
    this.acknowledge([i]);
    if (i.source === "board" && i.boardID) { nav.workBoard = i.boardID; nav.workTab = "tasks"; go("tasks"); return; }
    if (!i.pane) { openSession(i.agent, i.session); return; }
    await jumpToPane(i.agent, i.session);
    if (i.pane.socket) { await terminals.workspace(); go("terminals"); }
  }

  private async refreshActivity() {
    // Publish one snapshot even if the two calls finish in a different order.
    // Each failed read retains its last good result and reports its own error.
    await Promise.all([
      unlinkedTerminals().then(
        r => { this.terminals = r ?? []; this.terminalError = ""; },
        e => { this.terminalError = errText(e); },
      ),
      I<InboxItem[] | null>("Get").then(
        r => { this.all = r ?? []; this.sessionError = ""; },
        e => { this.sessionError = errText(e); },
      ),
    ]);
    observeInbox(this.all, this.terminals);
  }

  private reading: Promise<void> | null = null;
  private changedDuringRead = false;
  private changed() {
    if (this.reading) this.changedDuringRead = true;
    else void this.refresh();
  }

  refresh(): Promise<void> {
    if (this.reading) return this.reading;
    this.reading = Promise.all([
      this.refreshActivity(),
      getBoard().then(b => { this.failures = failedWork(b?.items ?? []); this.workError = ""; }, e => { this.workError = `Could not read failed work: ${errText(e)}`; }),
      getLiveDiscovery().then(r => {
        if (!r || typeof r.error !== "string" || typeof r.observedAt !== "string" || typeof r.stale !== "boolean" || typeof r.limited !== "boolean") {
          throw new Error("Invalid live discovery response");
        }
        this.discovery = r;
      }).catch(e => {
        this.discovery = { error: `Could not read Codex discovery: ${errText(e)}`, observedAt: this.discovery?.observedAt ?? "", stale: true, limited: this.discovery?.limited ?? false };
      }),
    ]).then(() => { this.loaded = true; }).finally(() => {
      this.reading = null;
      // Coalesce changes that arrived after either snapshot was taken.
      if (this.changedDuringRead) {
        this.changedDuringRead = false;
        return this.refresh();
      }
    });
    return this.reading;
  }
  constructor() {
    void this.refresh();
    Events.On("inbox:changed", () => this.changed());
    Events.On("board:changed", () => this.changed());
    setInterval(() => void this.refresh(), 30000);
  }

  /** The desktop notification when one starts waiting: the notify.waiting setting. */
  get notify(): boolean { return settings.get("notify.waiting", true); }

  async setNotify(on: boolean) { await settings.set("notify.waiting", on); }
}

export const inbox = new Inbox();
