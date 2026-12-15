import { errText, service } from "./api/rpc";
import { nav } from "./nav.svelte";
import type { ItemView } from "./preview-view";

export interface PreviewItem { name: string; title: string; source: string; mime: string; kind: "image" | "doc" }
export interface PreviewSet { id: string; title: string; created: string; pick: boolean; items: PreviewItem[] }
interface Data { mime: string; data: string }
interface Position { index: number; mode: "grid" | "large"; views?: Record<string, ItemView>; thumbnails?: boolean }
interface History { sets: PreviewSet[]; problems: string[]; pendingReviews?: string[] }

const P = service("PreviewService");

class Previews {
  set = $state<PreviewSet | null>(null);
  screen = $state<"library" | "viewer">("library");
  error = $state("");
  pollError = $state("");
  pending = $state(false);
  incoming = $state<PreviewSet | null>(null);
  history = $state<PreviewSet[]>([]);
  historyProblems = $state<string[]>([]);
  historyLoading = $state(false);
  historyError = $state("");
  /** Historical browsing never changes picks or completes a CLI review. */
  reviewing = $state(false);
  reviews = $state<PreviewSet[]>([]);
  /** grid shows every item; large shows items[index]. A set of one opens large. */
  mode = $state<"grid" | "large">("grid");
  index = $state(0);
  views = $state<Record<string, ItemView>>({});
  thumbnails = $state(false);
  compareIndex = $state<number | null>(null);
  picks = $state<number[]>([]);
  private reading = false;
  private seen = "";
  private readonly openedAt = Date.now();
  private cache = new Map<string, Promise<string>>();
  private selection = 0;
  private completed = new Set<string>();
  private historyReading: Promise<void> | null = null;

  start(): () => void {
    void this.refresh();
    const timer = setInterval(() => void this.refresh(), 1000);
    return () => clearInterval(timer);
  }

  async refresh() {
    if (this.reading) return;
    this.reading = true;
    const visit = this.selection;
    try {
      const set = await P<PreviewSet | null>("Latest", this.seen);
      this.pollError = "";
      if (!set) return;
      if (visit !== this.selection || nav.preview) {
        this.seen = set.id;
        this.incoming = set.id === this.set?.id ? null : set;
        void this.refreshHistory(true);
        return;
      }
      const fresh = Date.parse(set.created) >= this.openedAt;
      await this.adopt(set, true, visit);
      // Only acknowledge the publication after it loaded. A failed Picks
      // read must retry the same set on the next poll.
      if (visit === this.selection) {
        this.seen = set.id;
        this.incoming = null;
        this.pending = fresh;
      }
    } catch (e) { this.pollError = errText(e); }
    finally { this.reading = false; }
  }

  refreshHistory(afterPublication = false): Promise<void> {
    if (this.historyReading) {
      // A request started before Latest returned may lack this publication.
      // Queue a fresh read behind it. Concurrent callers share that read.
      return afterPublication ? this.historyReading.then(() => this.refreshHistory()) : this.historyReading;
    }
    this.historyLoading = true;
    const existingReviews = new Set(this.reviews.map(s => s.id));
    this.historyReading = (async () => { try {
      const result = await P<History>("History");
      this.history = result.sets;
      this.historyProblems = result.problems ?? [];
      if (result.pendingReviews) {
        const pending = result.sets.filter(s => result.pendingReviews!.includes(s.id) && !this.completed.has(s.id));
        const arrived = this.reviews.filter(s => !existingReviews.has(s.id) && !result.sets.some(old => old.id === s.id) && !this.completed.has(s.id));
        this.reviews = [...pending, ...arrived];
        if (this.set?.pick && result.sets.some(s => s.id === this.set!.id) && !this.reviews.some(s => s.id === this.set!.id)) this.reviewing = false;
      }
      this.historyError = "";
    } catch (e) { this.historyError = errText(e); }
    finally { this.historyLoading = false; this.historyReading = null; } })();
    return this.historyReading;
  }

  private async adopt(set: PreviewSet, reviewing: boolean, visit = ++this.selection) {
    await this.picking;
    let positionError = "";
    const [picks, position] = await Promise.all([
      set.pick ? P<number[]>("Picks", set.id) : Promise.resolve([]),
      P<Position | null>("Position", set.id).catch(e => { positionError = `Could not restore preview position: ${errText(e)}`; return null; }),
    ]);
    if (visit !== this.selection) return;
    if (this.incoming?.id === set.id) this.incoming = null;
    this.set = set; this.reviewing = reviewing; this.cache.clear();
    if (reviewing && set.pick && !this.reviews.some(s => s.id === set.id)) this.reviews = [...this.reviews, set];
    this.index = position && position.index >= 0 && position.index < set.items.length ? position.index : 0;
    this.mode = position?.mode === "large" || set.items.length === 1 ? "large" : "grid";
    this.views = position?.views ?? {}; this.thumbnails = position?.thumbnails ?? false; this.compareIndex = null;
    this.picks = picks; this.error = positionError; this.saveError = "";
    this.failedPicks = new Set();
    this.pickStates.set(set.id, picks);
  }

  private rememberTimer: ReturnType<typeof setTimeout> | undefined;
  updateView(setID: string, name: string, value: ItemView) {
    if (this.set?.id !== setID || !this.set.items.some(item => item.name === name)) return;
    const old = this.views[name];
    const next = { ...old, ...value };
    // Restoring scrollTop can itself dispatch a scroll event.
    if (!value.image && (next.scrollTop ?? 0) === (old?.scrollTop ?? 0) &&
        (next.readingScale ?? 1) === (old?.readingScale ?? 1)) return;
    this.views = { ...this.views, [name]: next };
    clearTimeout(this.rememberTimer);
    this.rememberTimer = setTimeout(() => void this.remember(), 250);
  }
  toggleThumbnails() { this.thumbnails = !this.thumbnails; void this.remember(); }
  compare(index: number | null) {
    if (index !== null && (index === this.index || this.set?.items[index]?.kind !== "image" || this.set?.items[this.index]?.kind !== "image")) return;
    this.compareIndex = index;
  }
  private saveError = "";
  private remembering: Promise<void> = Promise.resolve();
  // Navigation may follow a background preload. Only flush real changes:
  // a second viewer may already have saved a newer position.
  private flushPosition() {
    return this.rememberTimer !== undefined || this.saveError ? this.remember() : this.remembering;
  }
  remember(): Promise<void> {
    clearTimeout(this.rememberTimer);
    this.rememberTimer = undefined;
    if (!this.set) return this.remembering;
    const set = this.set;
    const views = Object.fromEntries(Object.entries(this.views).map(([name, view]) => [name, { ...view, ...(view.image ? { image: { ...view.image } } : {}) }]));
    const position: Position = { index: this.index, mode: this.mode, ...(Object.keys(views).length ? { views } : {}), ...(this.thumbnails ? { thumbnails: true } : {}) };
    this.remembering = this.remembering.then(async () => {
      try {
        await P("Remember", set.id, position);
        if (this.set === set && this.saveError) {
          if (this.error === this.saveError) this.error = "";
          this.saveError = "";
        }
      } catch (e) {
        if (this.set === set) this.error = this.saveError = `Could not save preview position: ${errText(e)}`;
      }
    });
    return this.remembering;
  }

  async select(id: string, kind?: PreviewItem["kind"]) {
    const visit = ++this.selection;
    await this.flushPosition();
    try {
      const set = await P<PreviewSet>("Open", id);
      if (visit !== this.selection) return;
      await this.adopt(set, false, visit);
      if (visit === this.selection) {
        if (kind) {
          const matching = set.items.findIndex(item => item.kind === kind);
          if (matching >= 0) {
            this.open(set.items[this.index]?.kind === kind ? this.index : matching);
          }
        }
        this.show("viewer");
      }
    } catch (e) { if (visit === this.selection) this.error = errText(e); }
  }

  async viewIncoming() {
    const set = this.incoming;
    if (!set) return;
    const visit = ++this.selection;
    await this.flushPosition();
    try {
      await this.adopt(set, true, visit);
      if (visit !== this.selection) return;
      this.show("viewer");
    } catch (e) { if (visit === this.selection) this.error = errText(e); }
  }

  async resumeReview(id: string) {
    const set = this.reviews.find(s => s.id === id);
    if (!set) { this.error = "That review is no longer active."; return; }
    const visit = ++this.selection;
    await this.flushPosition();
    try {
      await this.adopt(set, true, visit);
      if (visit === this.selection) this.show("viewer");
    } catch (e) { if (visit === this.selection) this.error = errText(e); }
  }

  private load(kind: string, i: number, f: () => Promise<string>): Promise<string> {
    const key = `${this.set?.id}:${kind}:${i}`;
    let p = this.cache.get(key);
    if (!p) { p = f(); this.cache.set(key, p); p.catch(() => this.cache.delete(key)); }
    return p;
  }
  private galleryCache = new Map<string, Promise<string>>();
  thumbnail(set: PreviewSet, i: number): Promise<string> {
    const key = `${set.id}:image:${set.items[i]?.name}`;
    let cached = this.galleryCache.get(key);
    if (!cached) {
      cached = P<Data>("Thumb", set.id, i).then(d => `data:${d.mime};base64,${d.data}`);
      this.galleryCache.set(key, cached);
      cached.catch(() => this.galleryCache.delete(key));
      if (this.galleryCache.size > 64) this.galleryCache.delete(this.galleryCache.keys().next().value!);
    }
    return cached;
  }
  excerpt(set: PreviewSet, i: number): Promise<string> {
    const key = `${set.id}:doc:${set.items[i]?.name}`;
    let cached = this.galleryCache.get(key);
    if (!cached) {
      cached = P<string>("Excerpt", set.id, i);
      this.galleryCache.set(key, cached);
      cached.catch(() => this.galleryCache.delete(key));
      if (this.galleryCache.size > 64) this.galleryCache.delete(this.galleryCache.keys().next().value!);
    }
    return cached;
  }
  thumb(i: number) { const id = this.set!.id; return this.load("t", i, async () => { const d = await P<Data>("Thumb", id, i); return `data:${d.mime};base64,${d.data}`; }); }
  full(i: number) { const id = this.set!.id; return this.load("f", i, async () => { const d = await P<Data>("Item", id, i); return `data:${d.mime};base64,${d.data}`; }); }
  doc(i: number) { const id = this.set!.id; return this.load("d", i, () => P<string>("Doc", id, i)); }

  cursor(i: number, mode = this.mode) {
    if (!this.set?.items.length) return;
    const index = Math.max(0, Math.min(i, this.set.items.length - 1));
    if (index === this.index && mode === this.mode) return;
    this.index = index;
    this.mode = mode;
    void this.remember();
  }
  open(i: number) { this.compareIndex = null; this.cursor(i, "large"); }
  back() { this.compareIndex = null; if (this.set && this.set.items.length > 1) this.cursor(this.index, "grid"); else this.browse(); }
  step(d: 1 | -1) { this.compareIndex = null; if (this.set?.items.length) this.cursor((this.index + d + this.set.items.length) % this.set.items.length); }

  /** Toggles run one after another, each deciding on/off from the picks the
   * one before it returned, so their answers cannot land out of order. */
  finishing = $state(false);
  private failedPicks = new Set<number>();
  private picking: Promise<void> = Promise.resolve();
  private pickStates = new Map<string, number[]>();
  togglePick(i = this.index): Promise<void> {
    const s = this.set;
    if (this.finishing || !this.reviewing || !s?.pick || s.items[i]?.kind !== "image") return this.picking;
    // A new viewer can replace this one while its queued writes finish.
    const failed = this.failedPicks;
    this.picking = this.picking.then(async () => {
      try {
        const picks = await P<number[]>("Pick", s.id, i, !(this.pickStates.get(s.id) ?? []).includes(i));
        this.pickStates.set(s.id, picks);
        if (this.set?.id === s.id) {
          this.picks = picks;
          if (failed.delete(i) && !failed.size) this.error = "";
        }
      } catch (e) {
        failed.add(i);
        if (this.set?.id === s.id) {
          this.error = `Could not save the selection for ${s.items[i].title}: ${errText(e)}. Try picking it again or reopen the review to load the saved choices.`;
        }
      }
    });
    return this.picking;
  }

  /** Adopt an explicitly requested snapshot without reopening it on the next poll. */
  present(set: PreviewSet) {
    void this.flushPosition(); ++this.selection;
    this.set = set; this.seen = set.id; this.incoming = null; this.cache.clear();
    this.reviewing = true;
    if (set.pick && !this.reviews.some(s => s.id === set.id)) this.reviews = [...this.reviews, set];
    this.failedPicks = new Set();
    this.pickStates.set(set.id, []);
    this.index = 0; this.mode = set.items.length === 1 ? "large" : "grid";
    this.views = {}; this.thumbnails = false; this.compareIndex = null;
    this.picks = []; this.error = ""; this.saveError = ""; this.show("viewer");
  }

  browse() {
    ++this.selection;
    void this.flushPosition();
    this.screen = "library"; this.compareIndex = null;
    void this.refreshHistory();
  }

  show(screen: "library" | "viewer" = "library") {
    this.screen = screen;
    this.pending = false;
    if (!nav.preview) nav.previewFullscreen = false;
    nav.preview = true;
    void this.refreshHistory();
    if (!this.set) void this.refresh();
  }

  // Navigating or clicking outside can dismiss the window, but must never
  // submit an unfinished selection to a waiting CLI.
  dismiss() {
    if (this.finishing) return;
    ++this.selection;
    void this.flushPosition();
    this.hide();
  }

  async close() {
    if (this.finishing) return;
    const visit = ++this.selection;
    void this.flushPosition();
    if (this.screen === "viewer" && this.set?.pick && this.reviewing) {
      const id = this.set.id;
      const failed = this.failedPicks;
      this.finishing = true;
      try {
        await this.picking;
        if (failed.size) return;
        await P("Close", id);
        this.completed.add(id);
        this.reviews = this.reviews.filter(s => s.id !== id);
      } catch (e) {
        if (visit === this.selection) this.error = `Could not finish preview review: ${errText(e)}`;
        return;
      } finally { this.finishing = false; }
      if (visit !== this.selection) return;
    }
    this.hide();
  }

  private hide() {
    this.reviewing = false;
    this.pending = false;
    nav.preview = false;
    nav.previewFullscreen = false;
  }
}

export const previews = new Previews();
