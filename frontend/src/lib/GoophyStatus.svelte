<script lang="ts">
  import { goophyHealth, type GoophyHealth } from "./api/models";
  import Button from "./ui/Button.svelte";

  // Blank means OpenCode's configured default. The service resolves it
  // locally and skips the request if another provider is selected.
  let { model }: { model: string } = $props();
  let status = $state<GoophyHealth>("");
  let busy = $state(false);
  let generation = 0;
  const messages: Record<Exclude<GoophyHealth, "">, string> = {
    ready: "Online · Model list accessible",
    offline: "Offline · Run goophy serve",
    login: "Sign-in required · Run goophy login",
    denied: "Access denied · Check your gateway permissions",
    missing: "Online · Selected model absent from the model list",
    timeout: "Request timed out · Check the proxy and upstream service",
    upstream: "Proxy reachable · Upstream request failed",
    invalid: "Unexpected model list · Check the configured proxy address",
    unreachable: "Could not reach the local proxy",
    config: "Could not read opencode.json",
    unconfigured: "Check the local proxy address in opencode.json",
    disabled: "Provider disabled in opencode.json",
    failed: "Could not check model access",
  };

  async function check(selected: string) {
    const n = ++generation;
    busy = true;
    try {
      const next = await goophyHealth(selected);
      if (n === generation) status = next;
    } catch {
      if (n === generation) status = "failed";
    } finally {
      if (n === generation) busy = false;
    }
  }

  $effect(() => {
    const selected = model;
    status = ""; busy = false;
    if (selected && !selected.startsWith("goophy/")) return;
    void check(selected);
    return () => { generation++; };
  });
</script>

{#if status || (busy && model.startsWith("goophy/"))}
  <div class="health">
    <div role="status" class:ok={status === "ready" && !busy} class:warn={status !== "ready" && !busy}>
      <strong>Goophy</strong> <span>{busy ? "Checking model access…" : status && messages[status]}</span>
    </div>
    <Button size="sm" variant="ghost" aria-label="Check Goophy again" aria-disabled={busy}
      title="Check the model list through the local proxy" onclick={() => { if (!busy) void check(model); }}>Recheck</Button>
  </div>
{/if}

<style>
  .health { display: flex; flex-wrap: wrap; gap: var(--sp-3); align-items: center; justify-content: space-between; margin-top: var(--sp-4); font-size: var(--fs-sm); }
  [role="status"] { flex: 1 1 12em; min-width: 0; color: var(--text-dim); overflow-wrap: anywhere; line-height: 1.55; }
  strong { color: var(--text); font-weight: 550; margin-right: var(--sp-3); }
  .ok { color: var(--ok); }
  .warn { color: var(--warn); }
</style>
