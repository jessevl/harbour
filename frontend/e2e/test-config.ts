/**
 * @file test-config.ts
 * @description Shared settings for the end-to-end tests: Jelle, the admin of the fake household the test backend seeds (HARBOUR_FAKE=1), timeouts, and the sign-in and API helpers.
 *
 * Override the password with HARBOUR_FAKE_PASSWORD when the backend runs with another one.
 */
import { mkdirSync, readFileSync, writeFileSync } from 'node:fs';
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { OWN_PORT, storageStateFor } from './ports';

/** Jelle's saved session on this worker's backend: each e2e backend has its own database, so each has its own token (e2e/ports.ts). */
export const STORAGE_STATE = storageStateFor(OWN_PORT);

export const TEST_USER = {
  email: 'jelle@harbour.test',
  password: process.env.HARBOUR_FAKE_PASSWORD ?? 'harbour-dev-only',
};

export const TIMEOUTS = {
  login: 15_000,
  navigation: 10_000,
};

const SIGN_INS_LOG = `e2e/.auth/sign-ins-${OWN_PORT}.json`;
/** The server lets one IP make five sign-ins (and accepted invitations) in a sliding minute; the suite keeps one under that, so a long run never meets the limiter whatever runs before. */
const SIGN_INS_ALLOWED = 4;
const SIGN_INS_WINDOW_MS = 61_000;

/** The times of recent sign-ins, kept in a file because Playwright starts a new worker (and forgets everything in memory) after every failed test. */
function recentSignIns(now: number): number[] {
  try {
    const stored: unknown = JSON.parse(readFileSync(SIGN_INS_LOG, 'utf8'));
    return Array.isArray(stored) ? stored.filter((t): t is number => typeof t === 'number' && now - t < SIGN_INS_WINDOW_MS) : [];
  } catch {
    return [];
  }
}

/**
 * Waits, if need be, until `cost` more password sign-ins fit under the server's limit, then notes them. Without it the
 * sign-ins of a long run add up across specs and a late one meets "Too many authentication attempts". The wait is added
 * to the running test's timeout. Each pass either returns or sleeps until the oldest entry expires, and the passes are capped.
 */
export async function paceSignIn(cost = 1): Promise<void> {
  for (let pass = 0; pass < 10; pass += 1) {
    const now = Date.now();
    const recent = recentSignIns(now);
    if (recent.length + cost <= SIGN_INS_ALLOWED) {
      mkdirSync('e2e/.auth', { recursive: true });
      writeFileSync(SIGN_INS_LOG, JSON.stringify([...recent, ...Array<number>(cost).fill(now)]));
      break;
    }
    const wait = (recent[recent.length + cost - SIGN_INS_ALLOWED - 1] ?? now) + SIGN_INS_WINDOW_MS - now + 200;
    try {
      test.setTimeout(test.info().timeout + wait);
    } catch {
      // Outside a test (a helper called from a hook): the hook's own timeout applies.
    }
    await new Promise((resolve) => setTimeout(resolve, Math.max(wait, 200)));
  }
}

/** Signs in through the form and waits for the app shell (the rail's sections). */
export async function login(page: Page, user: { email: string; password: string } = TEST_USER): Promise<void> {
  await paceSignIn();
  await page.goto('/');
  await page.getByLabel(/email address/i).fill(user.email);
  await page.getByLabel(/^password$/i).fill(user.password);
  await page.getByRole('button', { name: /^sign in$/i }).click();
  await expect(page.getByRole('navigation', { name: 'Sections' }).first()).toBeVisible({ timeout: TIMEOUTS.login });
}

/** Opens the app with the saved session (see global.setup.ts) and waits for the shell. */
export async function openSignedIn(page: Page, path = '/'): Promise<void> {
  await page.goto(path);
  await expect(page.getByRole('navigation', { name: 'Sections' }).first()).toBeVisible({ timeout: TIMEOUTS.login });
}

const tokens = new Map<string, string>();

/** Jelle's token from the session global.setup.ts saved, so specs do not spend the five password sign-ins a minute. */
function savedToken(email: string): string | null {
  if (email !== TEST_USER.email) return null;
  try {
    const state: unknown = JSON.parse(readFileSync(STORAGE_STATE, 'utf8'));
    if (typeof state !== 'object' || state === null || !('origins' in state) || !Array.isArray(state.origins)) return null;
    for (const origin of state.origins as Array<{ localStorage?: Array<{ name: string; value: string }> }>) {
      const item = origin.localStorage?.find((entry) => entry.name === 'harbour-auth');
      if (!item) continue;
      const auth: unknown = JSON.parse(item.value);
      if (typeof auth === 'object' && auth !== null && 'token' in auth && typeof auth.token === 'string' && auth.token) return auth.token;
    }
  } catch {
    // No saved session yet (global.setup.ts has not run): sign in with the password below.
  }
  return null;
}

/** A person's token, for calls to the API that the page does not make itself. Jelle's comes from the saved session; others are signed in once per worker, because the server allows five password sign-ins a minute per address. */
export async function tokenFor(request: APIRequestContext, user: { email: string; password: string } = TEST_USER): Promise<string> {
  const known = tokens.get(user.email) ?? savedToken(user.email);
  if (known) {
    tokens.set(user.email, known);
    return known;
  }
  await paceSignIn();
  const response = await request.post('/api/collections/users/auth-with-password', { data: { identity: user.email, password: user.password } });
  expect(response.ok()).toBe(true);
  const body: unknown = await response.json();
  if (typeof body !== 'object' || body === null || !('token' in body) || typeof body.token !== 'string') throw new Error('No token in the sign-in response');
  tokens.set(user.email, body.token);
  return body.token;
}

/** Jelle's token. */
export async function adminToken(request: APIRequestContext): Promise<string> {
  return tokenFor(request);
}

/**
 * The fixed moment (Monday 9 November 2026, 07:42 in Amsterdam), so the seed week is the current one. The time
 * is set, not fixed: it keeps running from there. A fixed `Date.now` would freeze the sync queue's retry backoff (a
 * failed send is retried when `nextAt` has passed), so one failed send would never be retried in the page.
 */
export async function pinClock(page: Page): Promise<void> {
  await page.clock.setSystemTime(new Date('2026-11-09T07:42:00+01:00'));
}
