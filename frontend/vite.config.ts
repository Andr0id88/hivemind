import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";

export default defineConfig({
  server: { host: "127.0.0.1", port: 9246, strictPort: true },
  // Keep the persistent terminal runtime separate from the app's shared UI.
  build: {
    // One stylesheet preserves the cascade across navigation and chunk retries.
    cssCodeSplit: false,
    rolldownOptions: {
      output: {
        codeSplitting: { groups: [{ name: "xterm", test: /node_modules\/@xterm\// }] },
      },
    },
  },
  plugins: [svelte()],
});
