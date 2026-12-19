/**
 * @file ports.ts
 * @description The e2e backends and which one a worker uses. `make e2e` starts one backend per Playwright worker, each with its own data directory and so its own seeded household, and each serving the production build in frontend/dist the way the container does. A worker talks only to its own backend, so one spec's cleanup never deletes what a spec in another worker is writing, and every spec can run in parallel.
 * Used by: playwright.config.ts, test-config.ts, global.setup.ts
 *
 * Playwright sets TEST_PARALLEL_INDEX (0 … workers − 1) in every worker process before it loads this file, and a worker
 * started again after a failed test keeps its index, so it comes back to the same backend. The runner process itself has
 * no index and reads 0.
 */

/** How many workers, and so how many backends. E2E_WORKERS overrides it; `--workers` on the command line must not exceed it. */
export const E2E_WORKERS = Math.max(1, Number(process.env.E2E_WORKERS ?? 4));

/** The first backend's port; the others follow it. E2E_BACKEND_PORT moves the block (parallel runs, a running `make dev`). */
export const BASE_PORT = Number(process.env.E2E_BACKEND_PORT ?? '8070');

/** The port of backend number `index`. */
export function backendPort(index: number): number {
  return BASE_PORT + index;
}

/** The port of this worker's own backend. */
export const OWN_PORT = backendPort(Number(process.env.TEST_PARALLEL_INDEX ?? 0));

/** This worker's own backend, which also serves the app: the base URL of every page and API call. */
export const OWN_URL = `http://localhost:${OWN_PORT}`;

/** Jelle's saved session for the backend on `port`; global.setup.ts writes one per backend. */
export function storageStateFor(port: number): string {
  return `e2e/.auth/jelle-${port}.json`;
}

/** The copy of frontend/dist the backend on `port` serves (the config copies it at start). */
export function distFor(port: number): string {
  return `.e2e-dist-${port}`;
}

/** The seeded seed week (Monday 9 November 2026), as the calendar range API asks for it. */
export const SEED_WEEK = '/api/calendar/range?from=2026-11-09&to=2026-11-16&tz=Europe/Amsterdam';

/** The objects of the seeded week on the backend on `port`, noted by global.setup.ts while that backend was fresh. */
export function seedWeekFor(port: number): string {
  return `e2e/.auth/seed-week-${port}.json`;
}
