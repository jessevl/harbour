/**
 * @file vite.config.ts
 * @description Vite build and dev-server config: React, TanStack Router file routes, Tailwind, aliases, and the /api, /dav and /_ proxy to the backend. 
 *
 * Ports come from HARBOUR_BACKEND_PORT / HARBOUR_FRONTEND_PORT (8070 / 3070).
 * The PWA plugin (vite-plugin-pwa, injectManifest) builds src/sw/sw.ts into /sw.js with the app shell precached, writes the manifest, and serves the worker under `npm run dev` too (the e2e specs rely on it). The app registers it itself (shell/pwa/usePWA.ts).
 */
import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';
import { tanstackRouter } from '@tanstack/router-plugin/vite';
import tailwindcss from '@tailwindcss/vite';
import { VitePWA } from 'vite-plugin-pwa';
import path from 'path';
import { lazyLucideCatalogue } from './frameer/src/build';

const backend = `http://localhost:${process.env.HARBOUR_BACKEND_PORT ?? '8070'}`;

// Each dev-server port keeps its own dependency cache: two servers that optimize one cache at the same time give a page two copies of React ("Invalid hook call" in Slate).
const frontendPort = Number(process.env.HARBOUR_FRONTEND_PORT ?? 3070);

export default defineConfig({
  cacheDir: frontendPort === 3070 ? 'node_modules/.vite' : `node_modules/.vite-${frontendPort}`,
  plugins: [lazyLucideCatalogue(), tanstackRouter({ target: 'react', autoCodeSplitting: true }), react(), tailwindcss(),
    VitePWA({
      strategies: 'injectManifest',
      srcDir: 'src/sw',
      filename: 'sw.ts',
      // The app registers the worker itself, lazily (shell/pwa/usePWA.ts, workbox-window); share.html never does.
      injectRegister: false,
      registerType: 'prompt',
      manifest: {
        id: '/',
        name: 'Harbour',
        short_name: 'Harbour',
        description: 'Mail, calendar and contacts for your household, on your own server.',
        // Frameer's tokens: --coral (the theme colour) and --canvas (the background), light values.
        theme_color: '#E8705F',
        background_color: '#F5F4F1',
        display: 'standalone',
        orientation: 'any',
        start_url: '/',
        scope: '/',
        icons: [
          // Windows shows the `any` icons as they are, so those have no backdrop; Android takes the maskable ones and iOS the apple-touch-icon.
          { src: '/icons/icon-no-backdrop-192.png', sizes: '192x192', type: 'image/png', purpose: 'any' },
          { src: '/icons/icon-no-backdrop-512.png', sizes: '512x512', type: 'image/png', purpose: 'any' },
          { src: '/icons/icon-maskable-192.png', sizes: '192x192', type: 'image/png', purpose: 'maskable' },
          { src: '/icons/icon-maskable-512.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
        ],
        // An installed Harbour is offered as the mail app for mailto: links (the browser asks once); Settings › Mail accounts asks for the same in a tab.
        protocol_handlers: [{ protocol: 'mailto', url: '/mail/compose?to=%s' }],
        shortcuts: [
          { name: 'Mail', url: '/mail', icons: [{ src: '/icons/shortcut-mail.png', sizes: '192x192', type: 'image/png' }] },
          { name: 'Calendar', url: '/calendar', icons: [{ src: '/icons/shortcut-calendar.png', sizes: '192x192', type: 'image/png' }] },
          { name: 'Contacts', url: '/contacts', icons: [{ src: '/icons/shortcut-contacts.png', sizes: '192x192', type: 'image/png' }] },
        ],
      },
      injectManifest: {
        globPatterns: ['**/*.{js,css,html,svg,png,woff2,webmanifest}'],
        // The icon catalogue is a lazy chunk no screen loads. Only the Latin subsets of the fonts are precached; the others load when a page needs them.
        globIgnores: ['assets/lucide-react-*', '**/*-{cyrillic,cyrillic-ext,greek,greek-ext,vietnamese,latin-ext,symbols2}-*.woff2', 'icons/icon-dark-*.png', 'icons/icon-{16,32,48,72,96,128,144,152,167,384}.png'],
        maximumFileSizeToCacheInBytes: 8 * 1024 * 1024,
      },
      // The worker also runs under `npm run dev`, which is how the e2e specs see it.
      devOptions: { enabled: true, type: 'module' },
    }),
  ],
  resolve: {
    alias: {
      '@': path.resolve(import.meta.dirname, './src'),
      '@frameer': path.resolve(import.meta.dirname, './frameer/src'),
      '@shared': path.resolve(import.meta.dirname, '../shared'),
    },
  },
  server: {
    // The sandboxed mail frame (opaque origin) fetches the mail font from here.
    cors: true,
    port: frontendPort,
    strictPort: true,
    proxy: {
      // /api is the app API; /dav is CalDAV and CardDAV (the address a device password points at); /_ is the PocketBase admin UI (dev only).
      '/api': { target: backend, changeOrigin: true },
      '/dav': { target: backend, changeOrigin: true },
      '/_': { target: backend, changeOrigin: true },
    },
  },
  build: {
    outDir: 'dist',
    sourcemap: false,
    
  },
});
