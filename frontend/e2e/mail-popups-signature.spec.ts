/**
 * @file mail-popups-signature.spec.ts
 * @description Mail on the seeded household: the reply scrolls into view on a long thread; a signature saves as you type (and when the page is left) and says so; Escape closes the innermost popup of a composer first; a search marks words from their start, never inside one; a press on the signature's picture keeps the cursor in the person's text. Everything is put back, since the seed is shared.
 */
import { expect, test, type Page } from '@playwright/test';
import { auth, draftIds, putBack, startReply } from './compose-helpers';
import { openMail, openThread } from './mail-open';
import { openSignedIn } from './test-config';

/** Settings › Mail accounts: Jelle's account row, then its Signature row, open in place. */
async function openSignature(page: Page) {
  await page.getByRole('button', { name: 'jelle@harbour.test', exact: true }).click();
  await page.getByRole('group', { name: 'jelle@harbour.test' }).getByRole('button', { name: /^Signature/ }).click();
}

// A 1x1 PNG.
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==', 'base64');

let keep = new Set<string>();
test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

test.describe('desktop', () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  test('Reply on a long thread scrolls the editor into view', async ({ page }) => {
    await openMail(page);
    await openThread(page, 'Car pool for football');
    await page.keyboard.press('r');
    const card = page.getByTestId('inline-compose');
    await expect(card).toBeVisible();
    await expect.poll(async () => card.evaluate((el) => el.getBoundingClientRect().bottom), { timeout: 5000 }).toBeLessThanOrEqual(900);
    expect(await card.evaluate((el) => el.getBoundingClientRect().top)).toBeGreaterThan(0);
    await expect(card.getByRole('toolbar', { name: 'Formatting' })).toBeInViewport();
  });

  test('Escape closes the popup, menu, link form and suggestions first, the reply only after', async ({ page }) => {
    await openMail(page);
    await startReply(page);
    const card = page.getByTestId('inline-compose');
    const nothingOpen = async () => {
      await expect(card).toBeVisible();
    };

    await card.getByRole('button', { name: 'Text colour and highlight' }).click();
    await expect(page.getByRole('dialog', { name: 'Text colour and highlight' })).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByRole('dialog', { name: 'Text colour and highlight' })).toHaveCount(0);
    await nothingOpen();

    await card.getByRole('button', { name: 'Send later' }).click();
    await expect(card.getByRole('button', { name: 'Send later' })).toHaveAttribute('aria-expanded', 'true');
    await page.keyboard.press('Escape');
    await expect(card.getByRole('button', { name: 'Send later' })).toHaveAttribute('aria-expanded', 'false');
    await nothingOpen();

    await card.getByRole('button', { name: 'Link', exact: true }).click();
    await expect(page.getByTestId('link-form')).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(page.getByTestId('link-form')).toHaveCount(0);
    await nothingOpen();

    const to = card.getByTestId('field-to').getByRole('combobox');
    await to.pressSequentially('ke');
    await expect(card.getByRole('listbox')).toBeVisible({ timeout: 10_000 });
    await page.keyboard.press('Escape');
    await expect(card.getByRole('listbox')).toHaveCount(0);
    await nothingOpen();

    // With nothing open, the next Escape folds the reply (the draft is kept).
    await page.keyboard.press('Escape');
    await expect(card).toHaveCount(0);
  });

  test('a search marks "day" at the start of words, not inside Friday', async ({ page }) => {
    await openMail(page);
    await page.getByRole('searchbox', { name: 'Search mail' }).fill('day');
    await page.keyboard.press('Enter');
    const results = page.getByRole('region', { name: 'Search results' });
    await expect(results.getByRole('button', { name: /Sports day on Friday/ }).first()).toBeVisible();
    const inside = await results.locator('mark').evaluateAll((marks) => marks.filter((m) => /\p{L}$/u.test(m.previousSibling?.textContent ?? '')).length);
    expect(inside).toBe(0);
    expect(await results.locator('mark').count()).toBeGreaterThan(0);
  });

  test('a signature saves as you type, says so, and is not lost by leaving', async ({ page, request }) => {
    const headers = await auth(request);
    const accounts = (await (await request.get('/api/mail/accounts', { headers })).json()) as Array<{ id: string; address: string; signature: string }>;
    const mine = accounts.find((a) => a.address === 'jelle@harbour.test');
    if (!mine) throw new Error('no account');
    const saved = async () => ((await (await request.get('/api/mail/accounts', { headers })).json()) as Array<{ address: string; signatureHtml: string }>).find((a) => a.address === 'jelle@harbour.test')?.signatureHtml ?? '';
    try {
      await openSignedIn(page, '/settings/mail-accounts');
      await openSignature(page);
      const editor = page.getByRole('textbox', { name: 'Signature of jelle@harbour.test' });
      await editor.click();
      await page.keyboard.press('Control+A');
      await page.keyboard.type('WE TYPED');
      // No blur: the editor still has the focus.
      await expect(page.getByTestId('signature-save-state').first()).toHaveText('Saved', { timeout: 8000 });
      expect(await saved()).toContain('WE TYPED');
      // A picture, then leaving at once.
      await page.getByTestId('signature-picture-input').first().setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: PNG });
      await expect(page.getByTestId('compose-picture').first()).toBeVisible({ timeout: 10_000 });
      await page.keyboard.type(' LEAVE');
      await page.getByRole('link', { name: 'Mail', exact: true }).first().click();
      await expect.poll(saved, { timeout: 8000 }).toContain('data:image/png');
      expect(await saved()).toContain('LEAVE');
    } finally {
      await request.patch(`/api/mail/accounts/${mine.id}`, { headers, data: { signature: mine.signature } });
    }
  });
});

test.describe('phone', () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true });

  test('a press on the signature picture leaves the cursor in the text above it', async ({ page, request }) => {
    const headers = await auth(request);
    const accounts = (await (await request.get('/api/mail/accounts', { headers })).json()) as Array<{ id: string; address: string; signature: string }>;
    const mine = accounts.find((a) => a.address === 'jelle@harbour.test');
    if (!mine) throw new Error('no account');
    try {
      await request.patch(`/api/mail/accounts/${mine.id}`, { headers, data: { signatureHtml: `<p>Best, Mila</p><p><img src="data:image/png;base64,${PNG.toString('base64')}" alt="logo"></p>` } });
      await openSignedIn(page, '/mail/compose');
      const body = page.getByTestId('compose-body');
      const picture = body.getByTestId('compose-picture');
      await expect(picture).toHaveCount(1);
      await picture.locator('img').tap({ force: true });
      await expect(page.getByRole('toolbar', { name: 'Picture' })).toHaveCount(0);
      await page.keyboard.type('Typed after the tap');
      const text = (await body.innerText()).replace(/\s+/g, ' ');
      expect(text.indexOf('Typed after the tap')).toBeGreaterThanOrEqual(0);
      expect(text.indexOf('Typed after the tap')).toBeLessThan(text.indexOf('--'));
    } finally {
      await request.patch(`/api/mail/accounts/${mine.id}`, { headers, data: { signature: mine.signature } });
    }
  });
});
