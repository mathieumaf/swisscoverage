import node from "@astrojs/node";
import react from "@astrojs/react";
import tailwindcss from "@tailwindcss/vite";
import type { AstroIntegration } from "astro";
import { defineConfig, passthroughImageService } from "astro/config";

// The production build of the server holds every package it uses, so the web
// image runs it without node_modules, and without the tools that build the
// site. The build only: `astro dev` stops answering when it bundles them.
const bundleServer: AstroIntegration = {
  name: "bundle-server",
  hooks: {
    "astro:config:setup": ({ command, updateConfig }) => {
      if (command === "build") {
        updateConfig({ vite: { ssr: { noExternal: true } } });
      }
    },
  },
};

// Pages are rendered on the server (decision 24 in docs/decisions.md), by the
// standalone Node server of @astrojs/node, which Bun runs. The languages are
// handled in src/i18n/locales.ts.
export default defineConfig({
  output: "server",
  adapter: node({ mode: "standalone" }),
  // React renders the map, in the browser only.
  integrations: [react(), bundleServer],
  server: {
    // This machine only. Pass --host to `astro dev` only on purpose.
    host: "127.0.0.1",
    port: 4321,
  },
  // Tailwind CSS styles every page (decision 26).
  vite: { plugins: [tailwindcss()] },
  // The site transforms no image, and the web image has no sharp, which
  // Astro's default image service needs.
  image: { service: passthroughImageService() },
  devToolbar: { enabled: false },
});
