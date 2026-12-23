import fs from "node:fs";
import path from "node:path";
import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import wails from "@wailsio/runtime/plugins/vite";

function excalidrawFonts(): Plugin {
  const fonts = fs.realpathSync(path.resolve(import.meta.dirname, "node_modules/@excalidraw/excalidraw/dist/prod/fonts"));
  const prefix = "/excalidraw/fonts/";
  return {
    name: "excalidraw-fonts",
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        if (!req.url?.startsWith(prefix)) return next();
        const rel = decodeURIComponent(req.url.slice(prefix.length).split("?")[0]);
        const file = path.join(fonts, rel);
        if (!file.startsWith(fonts + path.sep) || !fs.existsSync(file)) return next();
        res.setHeader("Content-Type", "font/woff2");
        fs.createReadStream(file).pipe(res);
      });
    },
    writeBundle(opts) {
      fs.cpSync(fonts, path.join(opts.dir ?? "dist", "excalidraw", "fonts"), { recursive: true });
    },
  };
}

export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  resolve: {
    alias: { "@": path.resolve(import.meta.dirname, "./src") },
  },
  build: { chunkSizeWarningLimit: 4000 },
  worker: { format: "es" },
  plugins: [react(), tailwindcss(), wails("./bindings"), excalidrawFonts()],
});
