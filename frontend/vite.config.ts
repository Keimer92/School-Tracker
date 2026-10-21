import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";

// Puertos configurables por sesión (permite dev Android y Windows independientes).
// El Taskfile de Wails usa VITE_PORT=9245 por defecto.
const devPort = Number(process.env.VITE_PORT) || 9245;
const hmrPort = Number(process.env.HMR_PORT) || devPort + 1;

// https://vite.dev/config/
export default defineConfig(async () => ({
  plugins: [svelte()],
  // Nota: Vite 8 soporta top-level await de forma nativa (el plugin
  // `vite-plugin-top-level-await` dependía de rollup, que Vite 8 ya no usa:
  // ahora compila con rolldown).
  build: {
    target: "es2020",
    minify: true,
    commonjsOptions: {
      transformMixedEsModules: true,
    },
  },
  esbuild: {
    target: "es2020",
    legalComments: "none",
    loader: "tsx",
  },
  optimizeDeps: {
    esbuildOptions: {
      target: "es2020",
      define: {
        global: "globalThis",
      },
    },
  },
  server: {
    port: devPort,
    strictPort: true,
    host: "0.0.0.0",
    hmr: false,
    watch: {
      ignored: ["**/build/**"],
    },
  },
}));
