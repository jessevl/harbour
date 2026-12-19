/**
 * @file mail-preview-print.spec.ts
 * @description Opening attachments and printing a mail: a PDF is asked for inline and opens in a new tab; a picture opens in the preview, where the arrow keys step through the mail's pictures and Escape closes it (the seed has no picture, so the body and the bytes are answered by the test); Print in the thread's menu opens the print view, which lists every message of the thread, asks the browser to print once and shows no app chrome on paper.
 */
import { expect, test } from '@playwright/test';
import { openMail, openThread, rowOf } from './mail-open';

test.use({ viewport: { width: 1440, height: 920 } });

const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAYAAABytg0kAAAAEklEQVR4nGNgYGD4z8DAwMAAAA8AAf8KtlUAAAAASUVORK5CYII=', 'base64');

test('a PDF opens in a new tab', async ({ page, context }) => {
  await openMail(page);
  await openThread(page, 'Car pool');
  await page.getByRole('button', { name: 'Open the message from Koos Bakker, 3 Nov' }).click();
  const popup = context.waitForEvent('page');
  const asked = page.waitForRequest((r) => r.url().includes('/attachments/') && r.url().endsWith('?inline=1'));
  await page.getByRole('button', { name: 'Open Car pool rota.pdf' }).click();
  await popup;
  await asked;
  // Headless Chromium has no PDF viewer, so the blob may end as a download there; the tab and the inline ask are what Harbour does.
});

test('a picture opens in the preview and the arrows step through the pictures', async ({ page }) => {
  await page.route(/\/api\/mail\/messages\/[^/]+\/body/, async (route) => {
    const response = await route.fetch();
    const body = await response.json();
    if (Array.isArray(body.attachments) && body.attachments.length > 0) {
      body.attachments.push({ part: '8', name: 'first.png', type: 'image/png', size: PNG.length, inline: false }, { part: '9', name: 'second.png', type: 'image/png', size: PNG.length, inline: false });
    }
    await route.fulfill({ response, json: body });
  });
  await page.route(/\/attachments\/[89]\?inline=1/, (route) => route.fulfill({ status: 200, contentType: 'image/png', body: PNG }));
  await openMail(page);
  await openThread(page, 'Car pool');
  await page.getByRole('button', { name: 'Open the message from Koos Bakker, 3 Nov' }).click();
  await page.getByRole('button', { name: 'Open first.png' }).click();
  const preview = page.getByTestId('attachment-preview');
  await expect(preview.getByRole('img', { name: 'first.png' })).toBeVisible();
  await expect(preview).toContainText('1 of 2');
  await page.keyboard.press('ArrowRight');
  await expect(preview.getByRole('img', { name: 'second.png' })).toBeVisible();
  await expect(preview).toContainText('2 of 2');
  await page.keyboard.press('Escape');
  await expect(preview).toBeHidden();
});

test('Print opens the print view of the whole thread and asks the browser to print once', async ({ page }) => {
  await page.addInitScript(() => {
    (window as unknown as { printCalls: number }).printCalls = 0;
    window.print = () => {
      (window as unknown as { printCalls: number }).printCalls += 1;
    };
  });
  await openMail(page);
  await rowOf(page, 'Car pool').click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Print' }).click();
  await expect(page).toHaveURL(/\/mail\/print\//);
  const view = page.getByTestId('mail-print');
  await expect(view.getByTestId('print-subject')).toContainText('Car pool for football');
  await expect(view.getByTestId('print-message')).toHaveCount(4);
  await expect(view).toContainText('Car pool rota.pdf');
  await expect.poll(() => page.evaluate(() => (window as unknown as { printCalls: number }).printCalls)).toBe(1);
  await page.emulateMedia({ media: 'print' });
  await expect(view.getByRole('button', { name: 'Print' })).toBeHidden();
  await expect(page.locator('nav').first()).toBeHidden();
});
