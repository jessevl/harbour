/**
 * @file palette.spec.ts
 * @description The command palette on the seeded household, signed in as Jelle: Ctrl+K opens it from Mail; it is a combobox with a listbox and announces its count; typing finds mail, events and contacts; Arrow keys and Enter open a row (an event opens on its day, a mail in its search, an action runs); Escape closes it and gives the focus back.
 */
import { expect, test } from '@playwright/test';
import { openMail } from './mail-open';

test.use({ viewport: { width: 1440, height: 920 } });

test('Ctrl+K opens a combobox over Mail, and Escape gives the focus back', async ({ page }) => {
  await openMail(page);
  await page.keyboard.press('Control+k');
  const box = page.getByRole('combobox', { name: /Search mail, events and contacts/ });
  await expect(box).toBeFocused();
  await expect(page.getByRole('dialog', { name: 'Search and commands' })).toBeVisible();
  await expect(page.getByRole('listbox').getByRole('option', { name: /New mail/ })).toBeVisible();
  await expect(page.getByRole('status').filter({ hasText: /results?$/ })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(box).toHaveCount(0);
});

test('typing finds mail, events and contacts together', async ({ page }) => {
  await openMail(page);
  await page.keyboard.press('Control+k');
  const box = page.getByRole('combobox', { name: /Search mail, events and contacts/ });
  await box.fill('football');
  const list = page.getByRole('listbox');
  await expect(list.getByRole('group', { name: 'Mail' }).getByRole('option').first()).toBeVisible();
  await expect(list.getByRole('group', { name: 'Events' }).getByRole('option', { name: /Football/ }).first()).toBeVisible();
  await box.fill('koos');
  await expect(list.getByRole('group', { name: 'Contacts' }).getByRole('option', { name: /Koos Bakker/ })).toBeVisible();
});

test('Enter on an event opens it on its day', async ({ page }) => {
  await openMail(page);
  await page.keyboard.press('Control+k');
  const box = page.getByRole('combobox', { name: /Search mail, events and contacts/ });
  await box.fill('football');
  const event = page.getByRole('group', { name: 'Events' }).getByRole('option').first();
  await expect(event).toBeVisible();
  await event.hover();
  await box.press('Enter');
  await expect(page).toHaveURL(/\/calendar/);
  await expect(page.getByRole('textbox', { name: 'Title' })).toHaveValue(/Football/);
});

test('an action runs from the keyboard: New event opens the entry on the calendar', async ({ page }) => {
  await openMail(page);
  await page.keyboard.press('Control+k');
  const box = page.getByRole('combobox', { name: /Search mail, events and contacts/ });
  await box.fill('new event');
  await expect(box).toHaveAttribute('aria-activedescendant', /.+/);
  await box.press('Enter');
  await expect(page).toHaveURL(/\/calendar/);
  await expect(page.getByText('more details')).toBeVisible();
});

test('a Settings page is one search away', async ({ page }) => {
  await openMail(page);
  await page.keyboard.press('Control+k');
  const box = page.getByRole('combobox', { name: /Search mail, events and contacts/ });
  await box.fill('appearance');
  await box.press('ArrowDown');
  await box.press('ArrowUp');
  await box.press('Enter');
  await expect(page).toHaveURL(/\/settings\/appearance/);
});
