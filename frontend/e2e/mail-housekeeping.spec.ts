/**
 * @file mail-housekeeping.spec.ts
 * @description Mark all as read and Empty Trash or Spam from the folder menu of the mail sidebar against the seeded backend: every folder offers "Mark all as read", only Trash and Spam offer "Empty …", and Empty asks first, says how many mails go and that it is for good; "Keep them" leaves everything as it was. The seed is shared with the other specs, so nothing is deleted here (the provider side is covered by the Go tests).
 */
import { expect, test } from '@playwright/test';
import { openMail } from './mail-open';

test.use({ viewport: { width: 1440, height: 920 }, actionTimeout: 10_000 });

test('the folder menu offers Mark all as read, and Empty only on Trash and Spam, after a confirmation', async ({ page }) => {
  await openMail(page);
  const pane = page.getByTestId('pane');
  await pane.getByRole('button', { name: /^Jelle/ }).click();
  const folders = pane.getByRole('list', { name: 'Folders of Jelle' });
  await expect(folders).toBeVisible();

  await folders.getByRole('link', { name: /^Inbox/ }).click({ button: 'right' });
  await expect(page.getByRole('menuitem', { name: 'Mark all as read' })).toBeVisible();
  await expect(page.getByRole('menuitem', { name: /^Empty/ })).toHaveCount(0);
  await page.keyboard.press('Escape');

  await folders.getByRole('link', { name: /^(Spam|Junk)/ }).click({ button: 'right' });
  await expect(page.getByRole('menuitem', { name: 'Mark all as read' })).toBeVisible();
  await page.getByRole('menuitem', { name: 'Empty Spam…' }).click();
  const ask = pane.getByRole('alertdialog', { name: /^Empty (Spam|Junk)/ });
  await expect(ask).toContainText(/Delete \d+ mails? from “(Spam|Junk)” at your provider for good/);
  await expect(ask).toContainText('cannot be undone');
  await ask.getByRole('button', { name: 'Keep them' }).click();
  await expect(ask).toHaveCount(0);

  await folders.getByRole('link', { name: /^Trash/ }).click({ button: 'right' });
  await expect(page.getByRole('menuitem', { name: 'Empty Trash…' })).toBeVisible();
});
