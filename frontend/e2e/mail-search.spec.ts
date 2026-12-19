/**
 * @file mail-search.spec.ts
 * @description Mail search filters on the seeded household: `from:` typed in the search field becomes the From filter and narrows the results to that sender; Has attachment narrows them to mail with an attachment (one letter of the seed has one); a filter alone is a search; the filters are in the URL; the Account filter shows with two accounts and limits the search to the Home mailbox; removing a filter widens the results again.
 */
import { expect, test } from '@playwright/test';
import { openMail } from './mail-open';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

test('from: and has:attachment narrow the results, and the filters can be taken off', async ({ page }) => {
  await openMail(page);
  const results = page.getByRole('region', { name: 'Search results' });
  const hit = (name: RegExp) => results.getByRole('button', { name });

  // A sender alone, typed into the field.
  await page.getByRole('searchbox', { name: 'Search mail' }).fill('from:koos@bakker.example');
  await page.keyboard.press('Enter');
  await expect(page).toHaveURL(/from=koos%40bakker\.example/);
  await expect(hit(/Car pool for football/).first()).toBeVisible();
  await expect(hit(/Sports day on Friday 13 November/)).toHaveCount(0);
  // The filters wait behind the Filters button, which counts the ones that are on.
  await expect(page.getByTestId('filter-count')).toHaveText('1');
  await page.getByRole('button', { name: /^Filters/ }).click();
  await expect(page.getByRole('button', { name: 'Remove the From filter koos@bakker.example' })).toBeVisible();

  // Koos's one letter with an attachment.
  await page.getByRole('button', { name: 'Has attachment' }).click();
  await expect(page).toHaveURL(/has=attachment/);
  await expect(page.getByRole('button', { name: 'Has attachment' })).toHaveAttribute('aria-pressed', 'true');
  await expect(hit(/Car pool for football/)).toHaveCount(1);

  // Words that are not in it find nothing; the filter stays.
  await page.getByRole('searchbox', { name: 'Search mail' }).fill('sports');
  await page.keyboard.press('Enter');
  await expect(results.getByText(/Nothing found for/)).toBeVisible();

  // Taking the sender off widens a search by attachment alone to every sender, and still not the letters without one.
  await page.getByRole('searchbox', { name: 'Search mail' }).fill('');
  await page.getByRole('button', { name: 'Remove the From filter koos@bakker.example' }).click();
  await expect(page).not.toHaveURL(/from=/);
  await page.getByRole('searchbox', { name: 'Search mail' }).fill('has:attachment');
  await page.keyboard.press('Enter');
  await expect(hit(/Car pool for football/)).toHaveCount(1);
  await expect(hit(/Sports day on Friday 13 November/)).toHaveCount(0);

  // Two accounts: the Account filter limits the search to the Home mailbox, which has no attachment.
  const account = results.getByRole('combobox', { name: 'Account' });
  await expect(account).toBeVisible();
  await account.click();
  await page.getByRole('option', { name: 'Home' }).click();
  await expect(page).toHaveURL(/account=/);
  await expect(results.getByText(/Nothing found for/)).toBeVisible();
});

test('typing at human speed keeps the focus and every key across the move to the search page', async ({ page }) => {
  await openMail(page);
  const field = page.getByRole('searchbox', { name: 'Search mail' });
  await field.click();
  await field.pressSequentially('rozenhoek sports', { delay: 30 });
  await expect(page).toHaveURL(/mail\/search/);
  await expect(field).toHaveValue('rozenhoek sports');
  await expect(field).toBeFocused();
  // Later keys still land after the results are there.
  await page.waitForTimeout(600);
  await page.keyboard.type(' day');
  await expect(field).toHaveValue('rozenhoek sports day');
});
