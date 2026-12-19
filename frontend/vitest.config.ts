/**
 * @file vitest.config.ts
 * @description Vitest config: globals, same aliases as Vite, and three projects. Component tests (`*.test.tsx`) run in jsdom, as do Frameer's tests (`frameer/src`);
 * tests of plain modules (`*.test.ts`) run in Node, because setting up jsdom was more than half of the suite's time.
 * A `.ts` test that needs the DOM says `@vitest-environment jsdom` in its header comment.
 */
import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';
import path from 'path';

export default defineConfig({
  plugins: [react()],
  test: {
    setupFiles: ['./vitest.setup.ts'],
    exclude: ['node_modules', 'dist', 'e2e'],
    globals: true,
    css: true,
    testTimeout: 10000,
    pool: 'forks',
    projects: [
      { extends: true, test: { name: 'node', environment: 'node', include: ['src/**/*.{test,spec}.ts'] } },
      { extends: true, test: { name: 'dom', environment: 'jsdom', include: ['src/**/*.{test,spec}.tsx'] } },
      // Frameer's own component tests (frameer/vitest.config.ts runs them in Frameer), so a submodule bump is checked against them here too.
      { extends: true, test: { name: 'frameer', environment: 'jsdom', include: ['frameer/src/**/*.{test,spec}.{ts,tsx}'],
        exclude: ['node_modules'] } },
    ],
    coverage: {
      provider: 'v8',
      reporter: ['text', 'json', 'html'],
      reportsDirectory: './coverage',
      exclude: ['node_modules/', 'dist/', 'e2e/', '**/*.d.ts', 'src/routeTree.gen.ts', 'src/main.tsx', 'src/routes/**'],
    },
  },
  resolve: {
    alias: {
      '@': path.resolve(import.meta.dirname, './src'),
      '@frameer': path.resolve(import.meta.dirname, './frameer/src'),
      '@shared': path.resolve(import.meta.dirname, '../shared'),
    },
  },
});
