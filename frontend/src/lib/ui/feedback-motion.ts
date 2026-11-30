// Brief feedback for explicit actions. Status text remains the source of truth.
// No frame loop, delayed replay, or animation on ordinary data refresh.
import { settings } from '../settings.svelte';

type Kind = 'reveal' | 'completion';
export type Feedback = { key: string; kind: Kind };

function visible(node: HTMLElement): boolean {
  if (!node.isConnected || document.hidden || !node.getClientRects().length) return false;
  let r = node.getBoundingClientRect();
  let left = Math.max(0, r.left), top = Math.max(0, r.top);
  let right = Math.min(innerWidth, r.right), bottom = Math.min(innerHeight, r.bottom);
  for (let parent: HTMLElement | null = node; parent; parent = parent.parentElement) {
    const style = getComputedStyle(parent);
    if (style.visibility !== 'visible' || style.display === 'none' || Number(style.opacity) === 0) return false;
    if (parent !== node && /(auto|scroll|hidden|clip)/.test(style.overflow + style.overflowX + style.overflowY)) {
      r = parent.getBoundingClientRect();
      left = Math.max(left, r.left); right = Math.min(right, r.right);
      top = Math.max(top, r.top); bottom = Math.min(bottom, r.bottom);
    }
  }
  return right > left && bottom > top;
}

function controller() {
  const media = matchMedia('(prefers-reduced-motion: reduce)');
  let animation: Animation | undefined, overlay: HTMLElement | undefined, target: HTMLElement | undefined;
  const allowed = () => document.documentElement.dataset.motion !== 'reduce' && !media.matches &&
    settings.get<string>('ui.reduce_motion', 'follow-os') !== 'on' &&
    settings.get<string>('terminal.motion', 'calm') !== 'off';
  function cancel() {
    const old = animation; animation = undefined;
    old?.cancel(); overlay?.remove(); overlay = undefined;
    intersection.disconnect(); visibility.disconnect(); target = undefined;
  }
  const sync = () => { if (target && (!allowed() || !visible(target))) cancel(); };
  const intersection = new IntersectionObserver(entries => {
    if (entries.some(e => e.target === target && !e.isIntersecting)) cancel();
  });
  const visibility = new MutationObserver(sync);
  const attributes = new MutationObserver(sync);
  attributes.observe(document.documentElement, { attributes: true, attributeFilter: ['data-motion'] });
  document.addEventListener('visibilitychange', sync);
  document.addEventListener('scroll', sync, true);
  media.addEventListener('change', sync);
  const off = settings.onChange(sync);
  return {
    play(node: HTMLElement, kind: Kind) {
      cancel();
      if (!allowed() || !visible(node) || typeof node.animate !== 'function') return;
      target = node; intersection.observe(node);
      for (let parent: HTMLElement | null = node; parent; parent = parent.parentElement) {
        visibility.observe(parent, { attributes: true, attributeFilter: ['class', 'style', 'hidden'] });
      }
      let animated = node;
      if (kind === 'completion') {
        overlay = document.createElement('span');
        overlay.setAttribute('aria-hidden', 'true');
        overlay.dataset.feedbackEdge = '';
        overlay.style.cssText = 'position:absolute;inset:0;pointer-events:none;border:1px solid var(--accent);border-radius:inherit;opacity:0;';
        node.append(overlay); animated = overlay;
      }
      const current = animation = animated.animate(kind === 'reveal'
        ? [{ opacity: .86 }, { opacity: 1 }]
        : [{ opacity: 0 }, { opacity: .65, offset: .25 }, { opacity: 0 }],
      { duration: kind === 'reveal' ? 140 : 700, easing: 'ease-out' });
      current.id = 'hivemind-feedback-' + kind;
      void current.finished.then(() => { if (animation === current) cancel(); }, () => {});
    },
    cancel,
    destroy() {
      cancel(); attributes.disconnect(); off();
      media.removeEventListener('change', sync);
      document.removeEventListener('visibilitychange', sync);
      document.removeEventListener('scroll', sync, true);
    },
  };
}

/** key is supplied only by an explicit action with a newly verified result. */
export function feedbackMotion(node: HTMLElement, initial: Feedback) {
  const motion = controller(), seen = new Set<string>();
  function update(value: Feedback) {
    if (!value.key) { motion.cancel(); return; }
    if (seen.has(value.key)) return;
    seen.add(value.key);
    // A mounted evidence panel has bounded local history; old keys never arrive
    // from polling because callers retain only their latest explicit action.
    if (seen.size > 64) seen.delete(seen.values().next().value!);
    motion.play(node, value.kind);
  }
  // Mounting a panel is not a new explicit action. Consume an existing key
  // so returning to a tab or filter cannot replay old feedback.
  if (initial.key) seen.add(initial.key);
  else update(initial);
  return { update, destroy: motion.destroy };
}

/** Native details keep their immediate keyboard/open behavior and static state. */
export function revealDetails(node: HTMLElement) {
  const motion = controller();
  const requested = new WeakSet<HTMLDetailsElement>();
  function click(event: Event) {
    const summary = event.target instanceof Element ? event.target.closest('summary') : null;
    const detail = summary?.parentElement;
    if (detail instanceof HTMLDetailsElement && node.contains(detail)) requested.add(detail);
  }
  function toggle(event: Event) {
    const detail = event.target;
    if (!(detail instanceof HTMLDetailsElement) || !requested.has(detail)) return;
    requested.delete(detail);
    if (detail.open) motion.play(detail, 'reveal'); else motion.cancel();
  }
  node.addEventListener('click', click);
  node.addEventListener('toggle', toggle, true);
  return { destroy() {
    motion.destroy(); node.removeEventListener('click', click); node.removeEventListener('toggle', toggle, true);
  } };
}
