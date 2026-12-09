import { defineConfig } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";

// Puertos configurables por sesión (permite dev Android y Windows independientes).
// El Taskfile de Wails usa VITE_PORT=9245 por defecto.
const devPort = Number(process.env.VITE_PORT) || 9245;
// Host que usa el cliente de HMR para conectarse. En Android el WebView corre
// en el teléfono y llega al Vite de la PC por `adb reverse`, así que para él
// también es `localhost`.
const hmrHost = process.env.HMR_HOST || "localhost";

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
    // HMR encendido y con el puerto EXPLÍCITO: la página no se sirve desde
    // Vite sino desde el asset server de Wails (otro puerto), así que el
    // cliente WebSocket, si adivinara por `location`, apuntaría al puerto
    // equivocado y nunca conectaría. Con `clientPort`/`host` fijos el cliente
    // va directo a Vite: en Windows a localhost:9245 y en Android al mismo
    // puerto publicado por `adb reverse tcp:9245 tcp:9245`.
    hmr: { host: hmrHost, clientPort: devPort, protocol: "ws" },
    watch: {
      ignored: ["**/build/**"],
    },
  },
}));
