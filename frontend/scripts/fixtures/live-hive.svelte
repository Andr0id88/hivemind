<script lang="ts">
  import LiveHive from "../../src/lib/LiveHive.svelte";
  import type { Level } from "../../src/lib/hive/sim";
  let level = $state<Level>("normal"), logo = $state(true);
  // Simulate an older caller/preferences cache. Removed options have no effect.
  const legacy = { wordmarkSwap: true };
  Object.assign(window, { liveHiveFixture: {
    level: (value: Level) => { level = value; },
    logo: (value: boolean) => { logo = value; },
  } });
</script>

<div style="position:relative;width:100vw;height:100vh">
  <LiveHive {level} {logo} names={false} heartbeat={false} {...legacy} />
</div>
