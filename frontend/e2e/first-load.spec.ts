/**
 * @file first-load.spec.ts
 * @description Two things a fresh install must get right: a person who signs in through a public link (the setup claim link, an invitation) while the server's config is still on its way lands in onboarding and stays there when the late config answer arrives; and onboarding, a page of its own, scrolls on a window shorter than its card, so its last control can be reached.
 * The claim link needs a server with a setup token, which these backends have not (the fake household exists); an invitation takes the same path (adoptSession, then /onboarding).
 */
import { expect, test } from '@playwright/test';
import { LATER, acceptInvitation, inviteAdult, notePaced, removeInvited } from './onboarding-helpers';

// The household goes back to the seed after each test (onboarding-helpers.ts removeInvited).
test.afterEach(async ({ request }) => removeInvited(request));

test.describe('signing in through a public link while the config is slow', () => {
  test.use({ storageState: { cookies: [], origins: [] } });
  test.describe.configure({ timeout: 150_000 });

  test('stays in onboarding when the config answers after the sign-in', async ({ page, request }) => {
    const path = await inviteAdult(request, 'Mira');
    notePaced();
    // The first /api/config of the page answers only after the person has finished the form.
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => (release = resolve));
    await page.route('**/api/config', async (route) => {
      await held;
      await route.continue();
    });
    await acceptInvitation(page, path, 'Mira');
    release();
    // The answer arrives; give the page time to act on it.
    await page.waitForTimeout(1500);
    await expect(page).toHaveURL(/\/onboarding$/);
    await expect(page.getByRole('heading', { level: 1, name: 'Welcome, Mira.' })).toBeVisible();
    await expect(page.getByLabel(/^password$/i)).toHaveCount(0);
  });
});

test.describe('onboarding on a short window', () => {
  test.use({ viewport: { width: 1280, height: 420 } });

  test('scrolls to the last control of the card', async ({ page }) => {
    await page.goto('/onboarding');
    const later = page.getByRole('button', { name: LATER });
    await expect(later).toBeAttached();
    // A person scrolls with the wheel; scrollIntoView would also move a container that has `overflow: hidden`.
    await page.mouse.move(640, 200);
    await page.mouse.wheel(0, 3000);
    await expect(later).toBeInViewport({ ratio: 1 });
  });
});
