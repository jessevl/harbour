/**
 * @file sender-logos.spec.ts
 * @description Sender colours and logos in a real browser against the seeded backend, whose logo lookup is the bundled fake (no internet): the school's and the energy supplier's rows show their logo in the avatar without changing its size, the thread's head shows it too, a person (Wil, a card in the Family book) keeps a coloured initial that is not gray, a conversation keeps its small initials, and with Sender logos off (Settings › Mail list) no logo is asked for at all.
 */
import { expect, test, type Page } from '@playwright/test';
import { openMail, openThread, openUpdates, rowOf } from './mail-open';
import { openSignedIn } from './test-config';

test.describe.configure({ mode: 'serial' });

/** The avatar of a row's single sender: the round box right of the lead column. */
const picture = (page: Page, subject: string) => rowOf(page, subject).getByTestId('sender-picture');

test.describe('desktop', () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  test('organisations show their logo, people their colour', async ({ page }) => {
    await openMail(page);
    const logoShows = async (subject: string) => {
      // A logo is fetched when its avatar comes near the screen.
      await rowOf(page, subject).scrollIntoViewIfNeeded();
      await expect(picture(page, subject)).toHaveAttribute('data-shown', 'true');
      const box = await picture(page, subject).boundingBox();
      expect(Math.round(box?.width ?? 0)).toBe(34);
      expect(Math.round(box?.height ?? 0)).toBe(34);
    };
    await logoShows('Sports day on Friday 13 November');

    // Wil is a person: no logo, and a colour of his own.
    const wil = rowOf(page, 'Play date Saturday?');
    await wil.scrollIntoViewIfNeeded();
    await expect(wil.getByTestId('sender-picture')).toHaveCount(0);
    const ring = await wil.locator('span[aria-hidden="true"][style*="--hue-"]').first().getAttribute('style');
    expect(ring).not.toContain('--hue-gray');
    // A conversation keeps its small initials.
    await expect(rowOf(page, 'Car pool for football').first().getByTestId('sender-picture')).toHaveCount(0);

    // The automated mail is under Updates: the energy supplier, the club, and the school's newsletter from its own
    // domain (nieuwsbrief@rozenhoek.example), which shows the same logo as the school.
    await openUpdates(page);
    for (const subject of ['Your annual statement is ready', 'Parkland youth news', 'Newsletter November']) await logoShows(subject);

    await page.getByRole('link', { name: 'Back to the Inbox' }).click();
    await openThread(page, 'Sports day on Friday 13 November');
    await expect(page.getByTestId('thread-pane').getByTestId('sender-picture').first()).toHaveAttribute('data-shown', 'true');
  });

  test('with Sender logos off nothing is asked for', async ({ page }) => {
    const asked: string[] = [];
    page.on('request', (r) => {
      if (r.url().includes('/api/mail/logo/')) asked.push(r.url());
    });
    await page.addInitScript(() => {
      window.localStorage.setItem('harbour-mail-prefs', JSON.stringify({ state: { senderLogos: false }, version: 1 }));
    });
    await openMail(page);
    await expect(rowOf(page, 'Sports day on Friday 13 November')).toBeVisible();
    await expect(page.getByTestId('sender-picture')).toHaveCount(0);
    expect(asked).toEqual([]);
  });

  test('Settings › Mail list turns Sender logos back on', async ({ page }) => {
    await page.addInitScript(() => {
      window.localStorage.setItem('harbour-mail-prefs', JSON.stringify({ state: { senderLogos: false }, version: 1 }));
    });
    await openSignedIn(page, '/settings/mail-list');
    const logos = page.getByRole('switch', { name: 'Sender logos' });
    await expect(logos).toHaveAttribute('aria-checked', 'false');
    await logos.click();
    await expect(logos).toHaveAttribute('aria-checked', 'true');
  });
});

test.describe('phone', () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });

  test('the rows show the logos', async ({ page }) => {
    await openMail(page);
    // A logo is fetched when its avatar comes near the screen; mail that other specs delivered can push the row below a phone's fold.
    await rowOf(page, 'Sports day on Friday 13 November').scrollIntoViewIfNeeded();
    await expect(picture(page, 'Sports day on Friday 13 November')).toHaveAttribute('data-shown', 'true');
  });
});
