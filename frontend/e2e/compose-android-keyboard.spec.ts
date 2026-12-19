/**
 * @file compose-android-keyboard.spec.ts
 * @description The compose body as Android's Chrome sees it (an Android user agent at 375 px, so slate-react takes its Android input path): the invisible keyboard catch follows the body directly (ui/rich/KeyboardCatch), a Backspace that removes a line and the letters after it land in the text, and the placeholder hides under a word that is still being composed. The keyboard itself staying up cannot be seen here: that is checked by hand on an Android emulator with HeliBoard.
 */
import { expect, test } from '@playwright/test';
import { draftIds, putBack } from './compose-helpers';
import { openMail } from './mail-open';

const ANDROID = 'Mozilla/5.0 (Linux; Android 15; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Mobile Safari/537.36';

test.use({ viewport: { width: 375, height: 812 }, hasTouch: true, userAgent: ANDROID });

let keep = new Set<string>();

test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

test('the body is followed by the keyboard catch, and a Backspace that removes a line keeps the letters after it', async ({ page }) => {
  await openMail(page);
  await page.getByRole('button', { name: 'Write a mail' }).click();
  const body = page.getByTestId('compose-body');
  await expect(body).toBeVisible();
  expect(await body.evaluate((el) => el.nextElementSibling?.hasAttribute('data-keyboard-catch') ?? false)).toBe(true);
  await expect(page.locator('[data-keyboard-catch]')).toHaveAttribute('aria-hidden', 'true');

  await body.click();
  await page.keyboard.type('alpha');
  await page.keyboard.press('Enter');
  await page.keyboard.press('Backspace');
  await page.keyboard.type('xy');
  await expect(body).toHaveText('alphaxy');
  await expect(body).toBeFocused();
});

test('the placeholder hides under a word that is still being composed', async ({ page }) => {
  await openMail(page);
  await page.getByRole('button', { name: 'Write a mail' }).click();
  const body = page.getByTestId('compose-body');
  await body.click();
  const placeholder = body.locator('[data-slate-placeholder]');
  await expect(placeholder).toBeVisible();
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Input.imeSetComposition', { text: 'alph', selectionStart: 4, selectionEnd: 4 });
  await expect(body).toHaveAttribute('data-has-text', '');
  await expect(placeholder).toHaveCSS('visibility', 'hidden');
  await cdp.send('Input.insertText', { text: 'alpha' });
  await expect(body).toHaveText('alpha');
});
