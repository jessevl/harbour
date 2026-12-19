/**
 * @file invite.spec.ts
 * @description The invitation: an admin makes a link for an adult without a sign-in, the link says "Welcome, Fenna. Jelle set up Harbour for your family.", accepting it signs her in and opens onboarding, "I'll do this later" opens the calendar, and the same link is a calm message the second time.
 * The fake household's adults both sign in and its kids never do (a kid's invitation is a 409), so the spec adds Fenna through the API and removes her after, which keeps the household as seeded for the specs that count its people (shell.spec.ts).
 */
import { expect, test } from '@playwright/test';
import { LATER } from './onboarding-helpers';
import { adminToken, paceSignIn } from './test-config';

test.use({ storageState: { cookies: [], origins: [] } });

/** The link is made through the API as Jelle would from People. */
test('an invitation link welcomes the person, signs them in once and is spent after', async ({ page, request }) => {
  const headers = { Authorization: await adminToken(request) };
  const added = await request.post('/api/household/people', { headers, data: { name: 'Fenna', role: 'adult' } });
  expect(added.ok()).toBe(true);
  const person: unknown = await added.json();
  const id = typeof person === 'object' && person !== null && 'id' in person ? String(person.id) : '';
  expect(id).not.toBe('');
  try {
    const answer = await request.post(`/api/household/people/${id}/invitation`, { headers });
    expect(answer.ok()).toBe(true);
    const invitation: unknown = await answer.json();
    const url = typeof invitation === 'object' && invitation !== null && 'url' in invitation ? String(invitation.url) : '';
    const path = new URL(url).pathname;

    await page.goto(path);
    await expect(page.getByRole('heading', { level: 1, name: 'Welcome, Fenna.' })).toBeVisible();
    await expect(page.getByText('Jelle set up Harbour for your family.')).toBeVisible();
    await page.getByLabel(/email address/i).fill(`fenna.${Date.now()}@harbour.test`);
    await page.getByLabel(/^password$/i).fill('a long enough password');
    await page.getByLabel(/^repeat the password$/i).fill('a long enough password');
    await paceSignIn(2);
    await page.getByRole('button', { name: 'Join the household' }).click();
    // Signed in, a new adult starts in onboarding; saying later opens the calendar in the shell.
    await expect(page).toHaveURL(/\/onboarding$/);
    await expect(page.getByRole('heading', { level: 1, name: 'Welcome, Fenna.' })).toBeVisible();
    await page.getByRole('button', { name: LATER }).click();
    await expect(page).toHaveURL(/\/calendar(\?|$)/);
    await expect(page.getByRole('navigation', { name: 'Sections' }).first()).toBeVisible();

    // The link is spent: the next visit is a calm message.
    await page.context().clearCookies();
    await page.evaluate(() => window.localStorage.clear());
    await page.goto(path);
    await expect(page.getByRole('heading', { level: 1, name: 'This link has done its job' })).toBeVisible();
  } finally {
    // Put the household back as seeded.
    expect((await request.delete(`/api/household/people/${id}`, { headers })).ok()).toBe(true);
  }
});

test('an unknown link is a calm message', async ({ page }) => {
  await page.goto('/invite/not-a-real-token');
  await expect(page.getByRole('heading', { level: 1, name: 'This link has done its job' })).toBeVisible();
});
