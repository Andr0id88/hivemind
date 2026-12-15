// Actual renderer, terminal view, xterm and settings row. Synthetic RPC only.
import assert from "node:assert/strict";
import fs from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { createServer } from "vite";
const { chromium } = await import(process.env.PLAYWRIGHT_MODULE || "playwright");
const out = process.env.HIVE_REVIEW_DIR || "/tmp/hivemind-wordmark";
await fs.mkdir(out, { recursive: true });
const server = await createServer({
  root: fileURLToPath(new URL("../", import.meta.url)),
  logLevel: "error",
  server: { host: "127.0.0.1", port: 0 },
});
await server.listen();
// Keep the raster backend fixed across the repeated canvas reads below.
const browser = await chromium.launch({
    executablePath: process.env.BROWSER_BIN,
    headless: true,
    args: ["--disable-accelerated-2d-canvas"],
  }),
  page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
const errors = [];
page.on("pageerror", (e) => errors.push(e.message));
await page.addInitScript(() => {
  // Compare all pixels without sending several MB of PNG data on every poll.
  window.hiveSnapshot = async (canvas) => {
    const pixels = canvas.getContext("2d").getImageData(0, 0, canvas.width, canvas.height);
    const digest = await crypto.subtle.digest("SHA-256", pixels.data);
    return Array.from(new Uint8Array(digest)).join(".");
  };
  window.hiveDraws = { scene: 0, light: 0 };
  const fill = CanvasRenderingContext2D.prototype.fillRect,
    clear = CanvasRenderingContext2D.prototype.clearRect;
  CanvasRenderingContext2D.prototype.fillRect = function (...a) {
    if (this.canvas.matches?.(".backdrop .scene")) window.hiveDraws.scene++;
    return fill.apply(this, a);
  };
  CanvasRenderingContext2D.prototype.clearRect = function (...a) {
    if (this.canvas.matches?.(".backdrop canvas:not(.scene)")) window.hiveDraws.light++;
    return clear.apply(this, a);
  };
});
const scene = () => page.locator(".backdrop canvas.scene"),
  light = () => page.locator(".backdrop canvas:not(.scene)");
const image = (locator) => locator.evaluate((c) => window.hiveSnapshot(c));
const set = (key, value) => page.evaluate(([k, v]) => window.wordmarkFixture.set(k, v), [key, value]);
const settle = () => page.waitForTimeout(400);
const advances = async (before, message) => {
  await page
    .waitForFunction(
      async (previous) => (await window.hiveSnapshot(document.querySelector(".backdrop canvas:not(.scene)"))) !== previous,
      before,
      { timeout: 10000 }
    )
    .catch((cause) => {
      throw new Error(message, { cause });
    });
};
try {
  await page.goto(`http://127.0.0.1:${server.httpServer.address().port}/scripts/fixtures/hive-wordmark.html`);
  await page.waitForFunction(() => window.wordmarkFixture);
  await page.waitForFunction(() => document.querySelector(".backdrop canvas")?.width > 500);
  await page.waitForTimeout(2200);
  await page.evaluate(() => window.wordmarkFixture.output(false));
  await settle();
  const style = page.getByRole("combobox");
  await style.waitFor();
  assert.equal(await style.getAttribute("data-value"), "pulse");
  const shade = () =>
    page.evaluate(() => {
      const layer = document.querySelector(".terminal-surface .reading");
      return layer?.getContext("2d").getImageData(Math.floor(layer.width * 0.72), 4, 1, 1).data[3] ?? 0;
    });
  assert((await shade()) > 120, "long output dims the artwork under the right column");
  const stable = await image(scene()),
    moving = await image(light()),
    before = await page.evaluate(() => ({ ...window.hiveDraws }));
  await page.waitForTimeout(1200);
  const after = await page.evaluate(() => ({ ...window.hiveDraws }));
  await advances(moving, "pulse advances after its dark interval");
  assert.equal(await image(scene()), stable, "stationary scene is cached");
  assert(after.light - before.light <= 18, "calm animation remains capped near 12 fps");
  await page.screenshot({ path: out + "/pulse-terminal.png" });
  await page.evaluate(() => window.wordmarkFixture.output("sparse"));
  await settle();
  await page.waitForFunction(() => {
    const layer = document.querySelector(".reading");
    return layer && layer.getContext("2d").getImageData(Math.floor(layer.width * 0.72), 4, 1, 1).data[3] < 10;
  });
  await page.screenshot({ path: out + "/pulse-sparse.png" });
  await page.evaluate(() => window.wordmarkFixture.output(false));
  await settle();
  await style.focus();
  await page.keyboard.press("Enter");
  await page.getByRole("option", { name: "Matrix reveal", exact: true }).click();
  assert.equal(await style.getAttribute("data-value"), "matrix");
  await settle();
  assert.equal(await image(scene()), stable, "styles share an untouched static hub without a permanently lit label");
  const rain = await image(light());
  await page.waitForTimeout(700);
  await advances(rain, "Matrix advances after its dark interval");
  await page.screenshot({ path: out + "/matrix-terminal.png" });
  await page.evaluate(() => window.wordmarkFixture.output("sparse"));
  await settle();
  await page.screenshot({ path: out + "/matrix-sparse.png" });
  await page.evaluate(() => window.wordmarkFixture.output(false));
  await settle();
  await set("terminal.motion", "off");
  await settle();
  const still = await image(light());
  await page.waitForTimeout(700);
  assert.equal(await image(light()), still, "Off remains still");
  await page.evaluate(() => window.wordmarkFixture.pause(true));
  await settle();
  const paused = await page.evaluate(() => ({ ...window.hiveDraws }));
  await page.evaluate(() => window.wordmarkFixture.sessions("working"));
  await page.waitForTimeout(300);
  assert.deepEqual(
    await page.evaluate(() => ({ ...window.hiveDraws })),
    paused,
    "Still session update does not draw behind popup"
  );
  await page.evaluate(() => window.wordmarkFixture.pause(false));
  await settle();
  assert((await page.evaluate(() => window.hiveDraws.scene)) > paused.scene, "resume draws pending session update");
  await set("terminal.motion", "normal");
  await page.emulateMedia({ reducedMotion: "reduce" });
  await settle();
  const reduced = await image(light());
  await page.waitForTimeout(700);
  assert.equal(await image(light()), reduced, "OS reduce freezes active scene");
  await page.emulateMedia({ reducedMotion: "no-preference" });
  await settle();
  const resumed = await image(light());
  await page.waitForTimeout(700);
  await advances(resumed, "motion resumes");
  await set("terminal.motion", "off");
  await set("terminal.hive_wordmark", "current");
  await settle();
  const original = await image(scene());
  await set("terminal.hive_logo", false);
  await settle();
  const hidden = await image(scene());
  assert.notEqual(original, hidden, "existing visibility switch hides current placement");
  await set("terminal.hive_logo", true);
  await settle();
  assert.equal(await image(scene()), original, "current placement exactly restores");
  await set("terminal.hive_wordmark", "pulse");
  await set("terminal.hive_logo", false);
  await settle();
  assert.equal(await image(scene()), hidden, "hiding etched lettering restores unmodified hub");
  await set("terminal.hive_logo", true);
  await set("terminal.background_focus", true);
  await settle();
  assert.equal(
    await page.locator(".backdrop").evaluate((e) => Number(getComputedStyle(e).opacity)),
    0.1925,
    "Focus dims the group"
  );
  await page.evaluate(() => window.wordmarkFixture.output(true));
  await settle();
  await page.screenshot({ path: out + "/pulse-split-focus.png" });
  await set("terminal.background", "none");
  await settle();
  assert.equal(await page.locator(".backdrop").count(), 0, "None unmounts artwork");
  await set("terminal.background", "live");
  await settle();
  await page.setViewportSize({ width: 800, height: 900 });
  await page.evaluate(() => window.wordmarkFixture.output(true));
  await settle();
  await page.screenshot({ path: out + "/pulse-narrow-split.png" });
  assert(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth + 1), "narrow layout fits");
  await page.evaluate(() => {
    Object.defineProperty(document, "hidden", { configurable: true, value: true });
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await settle();
  const asleep = await page.evaluate(() => ({ ...window.hiveDraws }));
  await page.evaluate(() => window.wordmarkFixture.sessions("idle"));
  await page.waitForTimeout(400);
  assert.deepEqual(await page.evaluate(() => ({ ...window.hiveDraws })), asleep, "hidden Still scene does not redraw");
  await page.evaluate(() => {
    Object.defineProperty(document, "hidden", { configurable: true, value: false });
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await settle();
  assert((await page.evaluate(() => window.hiveDraws.scene)) > asleep.scene, "visibility restores scene");
  await page.evaluate(() => window.wordmarkFixture.unmount());
  await settle();
  const ended = await page.evaluate(() => ({ ...window.hiveDraws }));
  await page.waitForTimeout(500);
  assert.deepEqual(await page.evaluate(() => ({ ...window.hiveDraws })), ended, "unmount stops rendering");
  await page.addInitScript(() => {
    const ImageClass = window.Image,
      src = Object.getOwnPropertyDescriptor(HTMLImageElement.prototype, "src");
    window.Image = function (...args) {
      const image = new ImageClass(...args);
      Object.defineProperty(image, "src", {
        get() {
          return src.get.call(image);
        },
        set(value) {
          if (String(value).startsWith("data:image/svg+xml")) {
            window.failedWordmark = true;
            queueMicrotask(() => image.dispatchEvent(new Event("error")));
          } else src.set.call(image, value);
        },
      });
      return image;
    };
    window.Image.prototype = ImageClass.prototype;
  });
  await page.reload();
  await page.waitForFunction(() => window.wordmarkFixture);
  await page.waitForTimeout(1800);
  await set("terminal.motion", "off");
  await settle();
  const fallback = await image(scene());
  assert(await page.evaluate(() => window.failedWordmark), "optional inline SVG image load was rejected");
  assert(
    await scene().evaluate((c) =>
      c
        .getContext("2d")
        .getImageData(0, 0, c.width, c.height)
        .data.some((v, i) => i % 4 !== 3 && v > 0)
    ),
    "optional lettering failure retains artwork"
  );
  await set("terminal.hive_wordmark", "current");
  await settle();
  assert((await image(scene())) === fallback, "missing lettering falls back to original placement");
  assert.deepEqual(errors, []);
  assert(
    !(await page.evaluate(() => window.fixtureCalls)).some((x) =>
      /TerminalService\.(Open|Place|OpenWorkspace|Send)$/.test(x)
    )
  );
  console.log(
    "PASS actual terminal/pulse/Matrix, cached12fps, keyboard setting, Off/Reduce/resume, paused+hidden Still updates, original/hide rollback, Focus, None, dense/split/narrow, unmount, optional SVG failure fallback. " +
      out
  );
} catch (e) {
  await page.screenshot({ path: out + "/failure.png" });
  await fs.writeFile(
    out + "/failure.txt",
    JSON.stringify(
      {
        errors,
        assets: await page.evaluate(() =>
          performance
            .getEntriesByType("resource")
            .map((r) => r.name)
            .filter((s) => s.includes("wordmark") && s.startsWith("http"))
        ),
        body: await page.locator("body").innerText(),
      },
      null,
      2
    )
  );
  throw e;
} finally {
  await browser.close();
  await server.close();
}
