# Live hive artwork

The v2 hub, worker, and two connector PNGs are AI-generated transparent artwork. They are independent sprites; animated cable routes, screen text, digital rain and the core pulse are rendered in `lib/hive/render.ts`.

- `hub-v2.png`: clean hub chassis, smoked glass, branching neural emblem and localized blue core light.
- `worker-v2.png`: clean worker chassis and blank glass; no unused blue fittings.
- `connector-left.png`, `connector-right.png`: four fitted plugs with rubber strain relief, lit for their respective casing faces.
- `wordmark-hub.png`: mini-hub logo, AI-generated from the hub and a black titanium wordmark. The transparent source is preserved; the renderer crops it, gently darkens only the miniature hub's neutral metal, and caches its blue light separately for a quiet pulse. It sits beneath the hub with a restrained occasional reflection across the lettering. `SidebarLogo.svelte` also displays the original artwork through full and hub-only SVG viewports, so the sidebar and terminal share the same connected identity. The logo toggle, heartbeat setting, animation level, and reduced-motion setting control its visibility and motion.
- `wordmark.svg` and `logo.webp`: retained earlier wordmarks.

The background always shows the HIVEMIND lettering.

The renderer grades the metal to reflective black once per cached material, using a nonlinear exposure curve to deepen midtones while retaining bright edge reflections, preserving the glass exposure and generated transparency. Keep the source sprites intact: crop coordinates, physical plug-tail anchors and silhouettes are documented in `lib/hive/layout.ts`. Cable simulation and drawing must use those same routes.

The first six slots form the inner group; six more form a compact outer ring. Visible connectors occupy two rows on the hub. Rear connections are hidden by the chassis. An unoccupied slot leaves a clean metal panel rather than an unused plug. The visual limit is twelve workers, with a `+N` indicator for additional sessions.

The original `hub.webp`, `node.webp` and `cuts.json` remain as historical source assets for the original extraction workflow; the live renderer uses the v2 PNGs.

The scene reserves 40% of the viewport on the left for reading and aligns the artwork to the right. The Obsidian terminal base is black; a cached, faint directional sheen gives the right side a black-glass finish without adding an animation loop.

The sheen uses a stationary, spatially feathered texture instead of an ordinary
low-opacity gradient. This avoids visible bands when near-black colours are
composited through the reading mask. It is repainted only when the scene changes;
the reading column stays black. Pulse, Matrix and the below-hub wordmark share
this treatment. The original hub digital rain remains independent of the
wordmark animation and follows the existing motion controls.
