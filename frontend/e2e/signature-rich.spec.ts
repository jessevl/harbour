/**
 * @file signature-rich.spec.ts
 * @description The rich signature on the seeded household: in Settings › Mail accounts a signature is written in the small editor (a bold word, a picture chosen from a file), saved when the editor loses focus, still there after a reload, and a new mail carries it below `--` with its picture as an inline picture of the draft (not an attachment). The account's signature is put back, and the draft removed, since the seed is shared.
 */
import { expect, test, type Page } from '@playwright/test';
import { auth, draftIds, putBack } from './compose-helpers';
import { openSignedIn } from './test-config';

/** Settings › Mail accounts: Jelle's account row, then its Signature row, open in place. */
async function openSignature(page: Page) {
  await page.getByRole('button', { name: 'jelle@harbour.test', exact: true }).click();
  await page.getByRole('group', { name: 'jelle@harbour.test' }).getByRole('button', { name: /^Signature/ }).click();
}

test.use({ viewport: { width: 1440, height: 920 } });

// A 1x1 PNG.
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg==', 'base64');

test('a signature with bold words and a picture is saved and lands under a new mail', async ({ page, request }) => {
  test.setTimeout(90_000);
  const headers = await auth(request);
  const keep = await draftIds(request);
  const accounts = (await (await request.get('/api/mail/accounts', { headers })).json()) as Array<{ id: string; address: string; signature: string }>;
  const mine = accounts.find((a) => a.address === 'jelle@harbour.test');
  if (!mine) throw new Error('no account');
  try {
    await openSignedIn(page, '/settings/mail-accounts');
    await openSignature(page);
    const editor = page.getByRole('textbox', { name: 'Signature of jelle@harbour.test' });
    await editor.click();
    await page.keyboard.type('Jelle SIGNATURE-RICH');
    await page.keyboard.press('Home');
    for (let i = 0; i < 5; i++) await page.keyboard.press('Shift+ArrowRight');
    await page.getByRole('button', { name: 'Bold' }).first().click();
    await page.getByTestId('signature-picture-input').first().setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: PNG });
    await expect(page.getByTestId('compose-picture').first()).toBeVisible({ timeout: 10_000 });
    await editor.blur();
    await expect.poll(async () => ((await (await request.get('/api/mail/accounts', { headers })).json()) as Array<{ address: string; signatureHtml: string }>).find((a) => a.address === 'jelle@harbour.test')?.signatureHtml ?? '').toContain('<strong>Jelle</strong>');

    await page.reload();
    await openSignature(page);
    await expect(page.getByTestId('compose-picture').first()).toBeVisible({ timeout: 10_000 });

    await page.goto('/mail/compose');
    const body = page.getByTestId('compose-body');
    await expect(body).toContainText('SIGNATURE-RICH');
    await expect(body.getByTestId('compose-picture')).toHaveCount(1);
    await expect(body.locator('strong')).toHaveText('Jelle');
    await expect(page.getByTestId('compose-attachment')).toHaveCount(0);
  } finally {
    await request.patch(`/api/mail/accounts/${mine.id}`, { headers, data: { signature: mine.signature } });
    await putBack(request, keep);
  }
});
