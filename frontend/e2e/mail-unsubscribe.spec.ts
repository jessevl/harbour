/**
 * @file mail-unsubscribe.spec.ts
 * @description Leaving a list on the seeded household: the November newsletter offers only a mailto link, so "Unsubscribe" asks first, nothing is made before Yes, and "Write the mail" opens a draft to the list's address, which is deleted afterwards. The seed has no signed list mail, so the one-click call is covered by the Go tests against a signed message.
 */
import { expect, test } from '@playwright/test';
import { draftIds, putBack } from './compose-helpers';
import { openMail, openThread, openUpdates } from './mail-open';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

let keep = new Set<string>();
test.beforeEach(async ({ request }) => {
  keep = await draftIds(request);
});
test.afterEach(async ({ request }) => {
  await putBack(request, keep);
});

test('a newsletter with a mailto link asks, then opens a draft to the list', async ({ page, request }) => {
  await openMail(page);
  await openUpdates(page);
  await openThread(page, 'Newsletter November');
  const line = page.getByTestId('unsubscribe-line');
  await expect(line).toBeVisible();
  await line.getByRole('button', { name: 'Unsubscribe' }).click();
  await expect(line).toContainText('Write to');
  expect((await draftIds(request)).size).toBe(keep.size);
  await line.getByRole('button', { name: 'Cancel' }).click();
  expect((await draftIds(request)).size).toBe(keep.size);
  await line.getByRole('button', { name: 'Unsubscribe' }).click();
  await line.getByRole('button', { name: 'Write the mail' }).click();
  await expect(page).toHaveURL(/\/mail\/compose\//);
  await expect(page.getByTestId('field-to').getByTestId('recipient')).toContainText('unsubscribe@rozenhoek.example');
  await expect(page.getByRole('textbox', { name: 'Subject' })).toHaveValue('unsubscribe');
});
