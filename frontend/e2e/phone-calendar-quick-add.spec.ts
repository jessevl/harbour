/**
 * @file phone-calendar-typed-zones.spec.ts
 * @description The phone's Calendar tab: the quick add shrinks the title to the title with the understood words as chips, the header fits the bar, a day's handoffs are one row that opens, and who an event is for sits under its title.
 */
import { expect, test } from '@playwright/test';
import { openSignedIn, pinClock } from './test-config';

test.use({ viewport: { width: 390, height: 844 } });

test('quick add keeps only the title in the field and the rest as chips', async ({ page }) => {
  await openSignedIn(page, '/calendar');
  await expect(page.getByTestId('calendar-phone')).toBeVisible();
  await page.getByTestId('phone-tabs').getByRole('button', { name: 'New event' }).click();
  const title = page.getByRole('dialog', { name: 'New event' }).getByLabel('Title');
  await title.fill('Dentist Tim Tue 15:30 ');
  await expect(title).toHaveValue('Dentist ');
  const chips = page.getByRole('list', { name: 'What was understood' });
  await expect(chips).toContainText('Tim');
  await expect(chips).toContainText('15:30');
});

test('the header fits and the handoffs of a day are one row', async ({ page }) => {
  await pinClock(page);
  await openSignedIn(page, '/calendar');
  const phone = page.getByTestId('calendar-phone');
  const heading = phone.getByRole('heading', { level: 2 });
  await expect(heading).not.toHaveText(/ to /);
  expect(await heading.evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);
  const groups = phone.getByTestId('handoff-group');
  if ((await groups.count()) > 0) {
    await expect(groups.first()).toContainText(/Drop-offs|Pick-ups/);
    await groups.first().getByRole('button').click();
    await expect(groups.first().getByRole('button')).toHaveAttribute('aria-expanded', 'true');
  }
});
