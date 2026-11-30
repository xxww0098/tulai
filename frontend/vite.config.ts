import { existsSync, realpathSync } from "node:fs";
import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

const sourceDir = realpathSync.native(path.resolve(import.meta.dirname, "src"));

export default defineConfig({
  plugins: [react(), tailwindcss()],
  resolve: {
    alias: {
      "@": sourceDir,
    },
  },
  server: {
    port: 5173,
    strictPort: true,
    watch: {
      ignored: ["**/.mygo/**", "**/build/**"],
    },
  },
  build: {
    outDir: "dist",
    emptyOutDir: true,
    target: "es2022",
    rolldownOptions: {
      checks: { circularDependency: true },
      onLog(level, log, logDefault) {
        if (log.code === "CIRCULAR_DEPENDENCY") {
          const includesSource = log.ids?.some((id) => {
            const file = id.split("?", 1)[0];
            return path.isAbsolute(file) && existsSync(file) && realpathSync.native(file).startsWith(sourceDir + path.sep);
          });
          if (includesSource) throw new Error(log.message);
        }
        logDefault(level, log);
      },
      output: {
        codeSplitting: {
          groups: [
            {
              name: "react",
              test: /node_modules[\\/](react|react-dom|scheduler|zustand)[\\/]/,
            },
            {
              name: "radix",
              test: /node_modules[\\/]@radix-ui[\\/]/,
            },
            {
              name: "icons",
              test: /node_modules[\\/]lucide-react[\\/]/,
            },
          ],
        },
      },
    },
  },
});
