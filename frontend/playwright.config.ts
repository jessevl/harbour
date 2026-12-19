/**
 * @file playwright.config.ts
 * @description Playwright config: one fresh backend per worker (empty data directory, the fake household with HARBOUR_FAKE=1), each serving the production build in frontend/dist, so every worker has its own household and every spec runs in parallel (e2e/ports.ts).
 *
 * `make e2e` builds backend/harbour (harbour.exe on Windows) and frontend/dist first (scripts/e2e.sh). Screenshot tests (tagged @visual) run only in the Playwright container (`make e2e-visual`, scripts/e2e-visual.sh), which sets PW_VISUAL=1 and E2E_EXTERNAL_SERVER=1 (the script starts the backend on the host); anywhere else they are skipped, so a screenshot is never compared on another platform's rendering. The fake household has Jelle (admin) and Mila with sign-ins; their password must match e2e/test-config.ts. Only Chromium runs for now.
 */
import path from 'node:path';
import { defineConfig, devices } from '@playwright/test';
import { E2E_WORKERS, OWN_URL, OWN_PORT, backendPort, distFor, storageStateFor } from './e2e/ports';

// The backend binary `make e2e` builds; `.exe` on Windows.
const backendBinary = path.join('..', 'backend', process.platform === 'win32' ? 'harbour.exe' : 'harbour');

/** One backend: empty data, the fake household, the clock fixed in the seed week, and the production build. */
function backendServer(port: number) {
  return {
    // Plain commands with `env`, no shell syntax: Playwright runs them through cmd.exe on Windows.
    // Each backend gets its own copy of the build, so the update-banner test can change one backend's worker file without the other workers' pages seeing a new version.
    command: `node -e "const fs=require('fs');fs.rmSync('.e2e-data-${port}',{recursive:true,force:true});fs.rmSync('${distFor(port)}',{recursive:true,force:true});fs.cpSync('dist','${distFor(port)}',{recursive:true})" && ${backendBinary} serve --http=127.0.0.1:${port} --dir .e2e-data-${port}`,
    // HARBOUR_PUBLIC_URL is the address devices, invitations and sitter links use; set to the address the pages use, so no admin notice about it shows.
    // HARBOUR_NOW fixes the server's clock in the seed week (Monday 9 November 2026, 07:42 in Amsterdam), the moment the specs pin in the page (e2e/test-config.ts pinClock), so the question Today asks never depends on the real date.
    env: {
      HARBOUR_FAKE: '1',
      HARBOUR_NOW: '2026-11-09T07:42:00+01:00',
      // HARBOUR_SUITE_APPS is what Yard sets: the rail's app switcher lists the other app (e2e/suite-switcher.spec.ts).
      HARBOUR_SUITE_APPS: 'Drift=https://drift.test',
      HARBOUR_PUBLIC_URL: `http://localhost:${port}`,
      HARBOUR_FRONTEND_DIR: path.resolve(import.meta.dirname, distFor(port)),
    },
    url: `http://localhost:${port}/api/health`,
    // Never reuse: a server already on the port may be someone's `make dev` with other data.
    reuseExistingServer: false,
    timeout: 120_000,
  };
}

export default defineConfig({
  testDir: './e2e',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 2 : 0,
  // One worker per backend (e2e/ports.ts); CI sets E2E_WORKERS for its machine.
  workers: E2E_WORKERS,
  // The HTML report carries the expected, actual and diff images of a failed screenshot; that is how a change is reviewed.
  reporter: [[process.env.CI ? 'github' : 'list'], ['html', { open: 'never' }]],

  // One baseline set, rendered by the pinned Playwright container (scripts/e2e-visual.sh); no {platform}.
  snapshotPathTemplate: '{testDir}/__screenshots__/{testFilePath}/{arg}{ext}',

  // @visual tests compare screenshots, which only the container renders the canonical way.
  grepInvert: process.env.PW_VISUAL ? undefined : /@visual/,

  use: {
    baseURL: OWN_URL,
    trace: 'on-first-retry',
    screenshot: 'only-on-failure',
  },

  projects: [
    { name: 'setup', testMatch: /global\.setup\.ts/ },
    {
      name: 'chromium',
      dependencies: ['setup'],
      testIgnore: [/global\.setup\.ts/],
      // Tests start signed in as Jelle on their worker's backend; the sign-in and invitation tests ask for an empty session.
      use: { ...devices['Desktop Chrome'], storageState: storageStateFor(OWN_PORT) },
    },
  ],

  // The container run has no Go binary of its own: the script starts the backend on the host.
  webServer: process.env.E2E_EXTERNAL_SERVER ? undefined : Array.from({ length: E2E_WORKERS }, (_, index) => backendServer(backendPort(index))),
});
