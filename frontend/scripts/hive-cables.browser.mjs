// Sample the composited cable layer using the actual sprites, theme and simulation.
import assert from "node:assert/strict";
import { fileURLToPath } from "node:url";
import { createServer } from "vite";
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || "playwright");
const server = await createServer({
  root: fileURLToPath(new URL("../", import.meta.url)),
  logLevel: "error",
  server: { host: "127.0.0.1", port: 0 },
});
await server.listen();
const browser = await chromium.launch({ executablePath: process.env.BROWSER_BIN, headless: true });
try {
  const page = await browser.newPage();
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  await page.goto("http://127.0.0.1:" + server.httpServer.address().port + "/scripts/fixtures/hive-wordmark.html");
  await page.waitForFunction(() => window.wordmarkFixture);
  await page.waitForFunction(() => document.querySelector(".backdrop canvas.scene")?.width > 500);
  // Start with a standing idle worker. A second session and a token increase can
  // arrive together, before the animation gets another frame to update its slots.
  await page.evaluate(() => window.wordmarkFixture.set("terminal.motion", "off"));
  await page.evaluate(() => window.wordmarkFixture.set("terminal.motion", "normal"));
  const routing = await page.evaluate(async () => {
    const { Hive } = await import("/src/lib/hive/sim.ts");
    const { observeStatus, observeInbox, sessions } = await import("/src/lib/pulses.ts");
    const result = [];
    const apply = Hive.prototype.apply;
    Hive.prototype.apply = function (pulse) {
      apply.call(this, pulse);
      if (pulse.kind === "spark") result.push({ lights: this.lights.length, hub: this.sharedAge === 0 });
    };
    try {
      const tokens = (tokens) => observeStatus([{ id: "codex", today: { tokens } }]);
      const initial = sessions();
      tokens(100);
      observeInbox([...initial, { agent: "codex", session: "new", state: "working" }]);
      tokens(200);
      observeInbox(initial);
      tokens(300);
      return result;
    } finally {
      Hive.prototype.apply = apply;
    }
  });
  assert.deepEqual(
    routing,
    [
      { lights: 0, hub: true },
      { lights: 1, hub: true },
    ],
    "each spark uses the latest inbox even within a single frame"
  );
  const runs = await page.evaluate(async () => {
    window.wordmarkFixture.unmount();
    const { HiveRenderer } = await import("/src/lib/hive/render.ts");
    const { Hive } = await import("/src/lib/hive/sim.ts");
    const sprites = {};
    for (const [key, file] of Object.entries({
      hub: "hub-v2",
      node: "worker-v2",
      logo: "wordmark-hub",
      connectorLeft: "connector-left",
      connectorRight: "connector-right",
    })) {
      const image = new Image();
      image.src = "/src/assets/hive/" + file + ".png";
      await image.decode();
      sprites[key] = image;
    }
    const scene = document.createElement("canvas"),
      light = document.createElement("canvas");
    document.body.append(scene, light);
    const renderer = new HiveRenderer(scene, light, sprites);
    return [1, 2].map((dpr) => {
      const hive = new Hive(() => 0.5);
      hive.level = "off";
      hive.sync(
        ["codex", "opencode", "claude"].map((agent) => ({ session: agent, agent, state: "idle", project: "example" }))
      );
      hive.level = "normal";
      hive.heartbeat = false;
      renderer.resize(1000, 780, dpr);
      const fit = { k: 1, cx: 500, cy: 390 };
      const look = { names: true, logo: true, wordmark: "current" };
      renderer.drawScene(hive, fit, look);
      // Clear span between the two sockets of worker 3, away from other cables.
      const box = [698, 421, 61, 68].map((n) => n * dpr);
      const sample = (canvas) => canvas.getContext("2d").getImageData(...box).data;
      const base = sample(scene);
      let persistent = 0;
      for (let i = 0; i < base.length; i += 4) if (base[i] - base[i + 2] > 25) persistent++;
      hive.apply({ kind: "spark", agent: "claude", strength: 1 });
      const coverage = [];
      for (let i = 0; i < 100; i++) {
        hive.step(0.02);
        renderer.drawLight(hive, fit, look, i * 20);
        const pixels = sample(light);
        const columns = new Set();
        for (let j = 3; j < pixels.length; j += 4) if (pixels[j] > 40) columns.add((j >> 2) % box[2]);
        coverage.push(columns.size / box[2]);
      }
      return {
        dpr,
        persistent,
        peak: Math.max(...coverage),
        waves: coverage.filter((v, i) => v > 0 && !coverage[i - 1]).length,
        rest: coverage.at(-1),
      };
    });
  });
  for (const r of runs) {
    assert.equal(r.persistent, 0, "unlit metal retains no agent colour");
    assert.ok(r.peak > 0.1 && r.peak < 0.8, "pulse covers only part of the visible cable " + JSON.stringify(r));
    assert.equal(r.waves, 2, "one outward and one return signal");
    assert.equal(r.rest, 0, "no light left on the cable");
  }
  assert.deepEqual(errors, []);
  console.log("PASS short cable pulses at both pixel ratios", runs);
} finally {
  await browser.close();
  await server.close();
}
