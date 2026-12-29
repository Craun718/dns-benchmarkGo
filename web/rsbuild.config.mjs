import { defineConfig } from "@rsbuild/core";
import { pluginReact } from "@rsbuild/plugin-react";

export default defineConfig({
  plugins: [pluginReact()],
  html: {
    title: "DNS-BenchGo",
    favicon: "./public/dns-benchmarkgo.svg",
  },
  output: {
    filenameHash: false,
  },
  performance: {
    chunkSplit: {
      strategy: "all-in-one",
    },
  },
});

