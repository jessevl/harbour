/**
 * @file mail-signature.spec.ts
 * @description A signature per mail account on the seeded household: Settings › Mail accounts saves Jelle's signature when the field loses focus, a new mail from that account carries it below a `--` line, and changing From to the Home mailbox (which has none) takes the untouched block away. The signature and the draft are put back, since the seed is shared with the other specs.
 */
import { expect, test, type APIRequestContext } from '@playwright/test';
import { auth, draftIds, putBack } from './compose-helpers';
import { openMail } from './mail-open';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

/** Empties Jelle's signature through the API. */
async function clearSignature(request: APIRequestContext): Promise<void> {
  const headers = await auth(request);
  const accounts: Array<{ id: string; address: string }> = await (await request.get('/api/mail/accounts', { headers })).json();
  const mine = accounts.find((a) => a.address === 'jelle@harbour.test');
  if (mine) await request.patch(`/api/mail/accounts/${mine.id}`, { headers, data: { signature: '' } });
}

test('a signature set in Settings is under a new mail and follows the From account', async ({ page, request }) => {
  const keep = await draftIds(request);
  try {
    await openMail(page);
    await page.getByRole('link', { name: 'Settings', exact: true }).first().click();
    await page.getByTestId('pane').getByRole('link', { name: 'Mail accounts' }).click();
    // Jelle's account row, then its Signature row, open in place.
    await page.getByRole('button', { name: 'jelle@harbour.test', exact: true }).click();
    await page.getByRole('group', { name: 'jelle@harbour.test' }).getByRole('button', { name: /^Signature/ }).click();
    const field = page.getByRole('textbox', { name: 'Signature of jelle@harbour.test' });
    await field.fill('Warm regards,\nJelle');
    const saved = page.waitForResponse((r) => r.url().includes('/api/mail/accounts/') && r.request().method() === 'PATCH');
    await field.blur();
    expect((await saved).status()).toBe(200);
    await expect(page.getByLabel('Preview of the signature').first()).toContainText('Warm regards,');

    await page.getByRole('link', { name: 'Mail', exact: true }).first().click();
    await page.getByRole('button', { name: 'Write a mail' }).click();
    const body = page.getByTestId('compose-body');
    await expect(body).toContainText('Warm regards,');
    await expect(body).toContainText('--');

    // The Home mailbox has no signature: the untouched block goes when From changes.
    await page.getByRole('combobox', { name: 'From' }).click();
    await page.getByRole('option', { name: /Home mailbox/ }).click();
    await expect(body).not.toContainText('Warm regards,', { timeout: 10_000 });
  } finally {
    await clearSignature(request);
    await putBack(request, keep);
  }
});
