/// <reference types="vitest/config" />
import { cpSync } from "node:fs";
import { resolve } from "node:path";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

// Excalidraw loads its fonts at runtime from window.EXCALIDRAW_ASSET_PATH.
// Copy them into the build so the app works offline (no CDN fetches).
const copyExcalidrawFonts = {
  name: "copy-excalidraw-fonts",
  closeBundle() {
    cpSync(
      resolve(__dirname, "node_modules/@excalidraw/excalidraw/dist/prod/fonts"),
      resolve(__dirname, "dist/fonts"),
      { recursive: true },
    );
  },
};

export default defineConfig({
  base: "./",
  plugins: [react(), copyExcalidrawFonts],
  define: { "process.env.IS_PREACT": JSON.stringify("false") },
  build: { outDir: "dist", emptyOutDir: true, chunkSizeWarningLimit: 4096 },
  test: { environment: "node", setupFiles: ["src/test-setup.ts"], server: { deps: { inline: [/@excalidraw/, /roughjs/] } } },
});
