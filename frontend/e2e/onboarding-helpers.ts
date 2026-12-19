/**
 * @file onboarding-helpers.ts
 * @description What the onboarding specs share: a new adult with an invitation link (Mila; the fake household's own Mila already signs in), accepting the invitation in the page, the controls of the fakes, and the words of the steps.
 * Used by: onboarding.spec.ts, onboarding-visual.spec.ts, first-load.spec.ts, invite.spec.ts.
 */
import { expect, type APIRequestContext, type Page } from '@playwright/test';
import { adminToken, paceSignIn } from './test-config';

let counter = 0;

/** The server lets one address accept five invitations a minute (the sign-in limiter); two leave room for the timed test (which notes its own with `notePaced`) and the suite's own sign-in. */
const ACCEPTS_PER_MINUTE = 2;
const accepted: number[] = [];

/** Waits, if need be, until another invitation may be accepted. Every pass either returns or drops an old entry, so it ends. */
async function paceInvitations(page: Page): Promise<void> {
  for (;;) {
    const now = Date.now();
    while (accepted.length > 0 && now - (accepted[0] ?? 0) > 61_000) accepted.shift();
    if (accepted.length < ACCEPTS_PER_MINUTE) break;
    await page.waitForTimeout((accepted[0] ?? now) + 61_000 - now + 200);
  }
  accepted.push(Date.now());
}

/** The timed test accepts on its own (nothing may wait inside the timer) and tells the limiter here. */
export function notePaced(): void {
  accepted.push(Date.now());
}

/** The people inviteAdult made that are still in the household. */
const invited: string[] = [];

/** A new adult called `name` and the path of her invitation link. Each call makes another person, so specs never share a connector; removeInvited takes them out again. */
export async function inviteAdult(request: APIRequestContext, name = 'Mila'): Promise<string> {
  const headers = { Authorization: await adminToken(request) };
  const person = await request.post('/api/household/people', { headers, data: { name, role: 'adult' } });
  expect(person.ok()).toBe(true);
  const body: unknown = await person.json();
  const id = typeof body === 'object' && body !== null && 'id' in body ? String(body.id) : '';
  invited.push(id);
  const invitation = await request.post(`/api/household/people/${id}/invitation`, { headers });
  expect(invitation.ok()).toBe(true);
  const link: unknown = await invitation.json();
  const url = typeof link === 'object' && link !== null && 'url' in link ? String(link.url) : '';
  return new URL(url).pathname;
}

/** Removes the people inviteAdult made (their connectors and mail accounts go with them), so the household is as seeded for the specs that run after on the same backend (shell.spec.ts counts its people). Run after each test. */
export async function removeInvited(request: APIRequestContext): Promise<void> {
  const headers = { Authorization: await adminToken(request) };
  for (const id of invited.splice(0)) {
    const answer = await request.delete(`/api/household/people/${id}`, { headers });
    expect(answer.ok(), `remove the invited person ${id}: ${answer.status()}`).toBe(true);
  }
}

/** Accepts the invitation at `path` in the page; the person lands on the first onboarding card. */
export async function acceptInvitation(page: Page, path: string, name = 'Mila'): Promise<string> {
  counter += 1;
  await paceInvitations(page);
  await paceSignIn(2);
  const email = `${name.toLowerCase()}.${Date.now()}.${counter}@harbour.test`;
  await page.goto(path);
  await page.getByLabel(/email address/i).fill(email);
  await page.getByLabel(/^password$/i).fill('a long enough password');
  await page.getByLabel(/^repeat the password$/i).fill('a long enough password');
  await page.getByRole('button', { name: 'Join the household' }).click();
  try {
    await expect(page).toHaveURL(/\/onboarding$/);
  } catch (error) {
    // Say why the invitation was not accepted.
    const words = await page.getByRole('alert').allTextContents();
    throw new Error(`Accepting the invitation did not open onboarding: ${words.join(' | ') || 'no message'}`, { cause: error });
  }
  await expect(page.getByRole('heading', { level: 1, name: `Welcome, ${name}.` })).toBeVisible();
  return email;
}

/** Controls of the in-process fakes (HARBOUR_FAKE=1 only). */
export async function fake(request: APIRequestContext, provider: 'microsoft' | 'google' | 'icloud', action: string): Promise<void> {
  const response = await request.post(`/api/fake/connectors/${provider}/${action}`, { headers: { Authorization: await adminToken(request) } });
  expect(response.ok(), `${provider} ${action}`).toBe(true);
}

export const START = /^Let.s start$/;
export const LATER = /^I.ll do this later$/;

/** The step's card, for scoping. */
export function card(page: Page) {
  return page.getByTestId('onboarding-card');
}

/** The signed-in person's token, from the page's storage. */
export async function pageToken(page: Page): Promise<string> {
  const raw = await page.evaluate(() => window.localStorage.getItem('harbour-auth') ?? '');
  const auth: unknown = JSON.parse(raw);
  if (typeof auth !== 'object' || auth === null || !('token' in auth) || typeof auth.token !== 'string') throw new Error('Not signed in');
  return auth.token;
}
