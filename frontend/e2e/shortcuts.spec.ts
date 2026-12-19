/**
 * @file shortcuts.spec.ts
 * @description The keyboard, through the one registry: in Mail j j moves down the list, e archives and ? opens the list of shortcuts; c opens compose; g c jumps to the calendar without opening compose; in the Week t, the arrows and n work.
 */
import { expect, test } from '@playwright/test';
import { openWeek } from './calendar-helpers';
import { openMail, rowOf } from './mail-open';

test.use({ viewport: { width: 1440, height: 920 } });

test('Mail: j j moves down, e archives, ? lists the keys, c opens the compose window', async ({ page }) => {
  await openMail(page);
  await page.keyboard.press('j');
  await expect(page.getByTestId('thread-pane')).toBeVisible();
  const first = await page.getByTestId('thread-subject').innerText();
  await page.keyboard.press('j');
  await expect(page.getByTestId('thread-subject')).not.toHaveText(first);
  const second = await page.getByTestId('thread-subject').innerText();
  await page.keyboard.press('e');
  await expect(rowOf(page, second)).toHaveCount(0);
  await page.getByText('Archived', { exact: true }).waitFor();
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(rowOf(page, second)).toBeVisible();
  await page.keyboard.press('?');
  await expect(page.getByTestId('shortcut-list')).toContainText('Reply to the sender');
  await page.keyboard.press('Escape');
  await page.keyboard.press('c');
  await expect(page.getByTestId('floating-window')).toBeVisible();
});

test('g c jumps to the calendar and opens no compose', async ({ page }) => {
  await openMail(page);
  await rowOf(page, 'Can you take Tim to the dentist').click();
  await expect(page.getByTestId('thread-pane')).toBeVisible();
  await page.keyboard.press('g');
  await page.keyboard.press('c');
  await expect(page).toHaveURL(/\/calendar/);
  await expect(page.getByTestId('floating-window')).toHaveCount(0);
});

test('Week: t, the arrows and n', async ({ page }) => {
  await openWeek(page);
  await expect(page.getByText('9 to 15 November').first()).toBeVisible();
  await page.keyboard.press('ArrowRight');
  await expect(page.getByText('16 to 22 November').first()).toBeVisible();
  await page.keyboard.press('ArrowLeft');
  await page.keyboard.press('ArrowLeft');
  await expect(page.getByText('2 to 8 November').first()).toBeVisible();
  await page.keyboard.press('t');
  await expect(page.getByText('9 to 15 November').first()).toBeVisible();
  await page.keyboard.press('n');
  await expect(page.getByRole('textbox').first()).toBeFocused();
});
