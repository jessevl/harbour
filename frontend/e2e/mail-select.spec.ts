/**
 * @file mail-select.spec.ts
 * @description Selecting several threads on the seeded household: X selects the open thread, a row's checkbox and Shift-click select a range, Ctrl+A selects the page and Escape clears; the floating pill counts them and offers named icons; Archive takes the rows out at once and its one Undo brings them back; the star is set on all and shows pressed; B opens Snooze and / goes to the search box. Every change is put back, since the seed is shared with the other specs.
 */
import { expect, test } from '@playwright/test';
import { openMail, openThread, rowOf } from './mail-open';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

const A = 'Sports day on Friday 13 November';
const B = 'Car pool for football, Wednesdays';
const C = 'Idris turns 8!';

const box = (page: import('@playwright/test').Page, subject: string) => page.getByRole('checkbox', { name: `Select ${subject}` });

test('X selects the open thread, the checkbox and Shift extend, Ctrl+A takes the page and Escape clears', async ({ page }) => {
  await openMail(page);
  const bar = page.getByTestId('selection-bar');
  await expect(bar).toHaveCount(0);

  await openThread(page, A);
  await page.keyboard.press('x');
  await expect(page.getByRole('status', { name: '1 selected' })).toBeVisible();
  await expect(rowOf(page, A)).toHaveAttribute('data-selected', 'true');
  await expect(box(page, A)).toBeChecked();
  // The pill is a count and icons with names.
  for (const name of ['Archive', 'Snooze', 'Move', 'Star', 'Unread', 'Trash', 'Clear selection']) await expect(bar.getByRole('button', { name, exact: true })).toBeVisible();
  await expect(bar.getByRole('button', { name: 'Archive' })).toHaveText('');
  await page.keyboard.press('Escape');
  await expect(bar).toHaveCount(0);

  // A checkbox, then Shift on another: the rows between are selected too.
  await rowOf(page, A).hover();
  await box(page, A).click();
  await rowOf(page, C).hover();
  await box(page, C).click({ modifiers: ['Shift'] });
  const count = await bar.getByRole('status').innerText();
  expect(Number(count)).toBeGreaterThanOrEqual(2);
  await expect(rowOf(page, A)).toHaveAttribute('data-selected', 'true');
  await expect(rowOf(page, C)).toHaveAttribute('data-selected', 'true');

  // Shift+X from the open thread extends to it.
  await page.keyboard.press('Escape');
  await box(page, A).click();
  await rowOf(page, B).locator('a').focus();
  await page.keyboard.press('Shift+x');
  await expect(rowOf(page, B)).toHaveAttribute('data-selected', 'true');

  // Past the pane's divider, which reaches 6 px over the list's edge.
  await page.getByTestId('thread-list').click({ position: { x: 12, y: 4 } });
  await page.keyboard.press('Control+a');
  const rows = await page.getByTestId('thread-row').count();
  await expect(page.getByRole('status', { name: `${rows} selected` })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(bar).toHaveCount(0);
  await expect(page.getByTestId('thread-row').first()).not.toHaveAttribute('data-selected', 'true');
});

test('Archive takes the selected rows out at once and its Undo brings them back', async ({ page }) => {
  await openMail(page);
  await rowOf(page, A).hover();
  await box(page, A).click();
  await rowOf(page, B).hover();
  await box(page, B).click();
  await expect(page.getByRole('status', { name: '2 selected' })).toBeVisible();
  await page.getByTestId('selection-bar').getByRole('button', { name: 'Archive' }).click();
  await expect(rowOf(page, A)).toHaveCount(0);
  await expect(rowOf(page, B)).toHaveCount(0);
  await expect(page.getByTestId('selection-bar')).toHaveCount(0);
  await expect(page.getByText('Archived 2 conversations')).toBeVisible();
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(rowOf(page, A)).toBeVisible();
  await expect(rowOf(page, B)).toBeVisible();
});

test('the star is set on every selected thread and shows pressed, then comes off', async ({ page }) => {
  await openMail(page);
  for (const subject of [A, B]) {
    await rowOf(page, subject).hover();
    await box(page, subject).click();
  }
  const star = page.getByTestId('selection-bar').getByRole('button', { name: 'Star', exact: true });
  await expect(star).toHaveAttribute('aria-pressed', 'false');
  await star.click();
  await expect(star).toHaveAttribute('aria-pressed', 'true');
  // A starred row keeps its star in its end column.
  await expect(rowOf(page, A).getByTestId('row-starred')).toBeVisible();
  await expect(rowOf(page, B).getByTestId('row-starred')).toBeVisible();
  await star.click();
  await expect(star).toHaveAttribute('aria-pressed', 'false');
  await expect(rowOf(page, A).getByTestId('row-starred')).toHaveCount(0);
});

test('B opens Snooze for the selection and / goes to the search box', async ({ page }) => {
  await openMail(page);
  await rowOf(page, A).hover();
  await box(page, A).click();
  await page.keyboard.press('b');
  await expect(page.getByRole('menuitem', { name: 'Tomorrow 07:30' })).toBeVisible();
  await page.keyboard.press('Escape');
  await expect(page.getByRole('menu')).toHaveCount(0);
  await page.keyboard.press('Escape');
  await expect(page.getByTestId('selection-bar')).toHaveCount(0);
  await page.keyboard.press('/');
  await expect(page.getByRole('searchbox', { name: 'Search mail' })).toBeFocused();
});

test('a selected thread dragged onto a folder moves them all', async ({ page }) => {
  await openMail(page);
  const pane = page.getByTestId('pane');
  const target = pane.getByRole('link', { name: /^Archive/ }).first();
  await expect(target).toBeVisible();
  for (const subject of [A, B]) {
    await rowOf(page, subject).hover();
    await box(page, subject).click();
  }
  await rowOf(page, A).dragTo(target);
  await expect(rowOf(page, A)).toHaveCount(0);
  await expect(rowOf(page, B)).toHaveCount(0);
  // Put the seed back.
  await target.click();
  await box(page, A).check();
  await box(page, B).check();
  await page.getByTestId('selection-bar').getByRole('button', { name: 'Back to Inbox' }).click();
  await page.getByTestId('pane').getByRole('link', { name: /^Inbox/ }).first().click();
  await expect(rowOf(page, A)).toBeVisible();
  await expect(rowOf(page, B)).toBeVisible();
});

test.describe('on a phone', () => {
  test.use({ viewport: { width: 375, height: 812 }, hasTouch: true });

  test('Select in the row menu starts selecting, taps then select instead of opening, and the pill floats above the tab bar', async ({ page }) => {
    await openMail(page);
    await expect(page.getByRole('checkbox')).toHaveCount(0);
    await rowOf(page, A).click({ button: 'right' });
    await page.getByRole('menuitem', { name: 'Select' }).click();
    await expect(page.getByRole('status', { name: '1 selected' })).toBeVisible();
    await expect(rowOf(page, A)).toHaveAttribute('data-selected', 'true');
    await expect(page.getByTestId('phone-tabs')).toBeVisible();
    await rowOf(page, B).locator('a').click();
    await expect(page.getByRole('status', { name: '2 selected' })).toBeVisible();
    await expect(page.getByTestId('phone-thread')).toHaveCount(0);
    const bar = page.getByTestId('selection-bar');
    for (const name of ['Archive', 'Star', 'Unread', 'Trash', 'Clear selection']) await expect(bar.getByRole('button', { name, exact: true })).toBeVisible();
    // The pill floats above the tab bar without covering it, and every target is 44 px.
    const pill = await bar.boundingBox();
    const tabs = await page.getByTestId('phone-tabs').boundingBox();
    expect(pill && tabs && pill.y + pill.height <= tabs.y).toBe(true);
    for (const button of await bar.getByRole('button').all()) {
      const size = await button.boundingBox();
      expect(size?.height ?? 0).toBeGreaterThanOrEqual(43.5);
      expect(size?.width ?? 0).toBeGreaterThanOrEqual(43.5);
    }
    await bar.getByRole('button', { name: 'Clear selection' }).click();
    await expect(bar).toHaveCount(0);
    await expect(page.getByTestId('phone-tabs')).toBeVisible();
    await expect(page.getByRole('checkbox')).toHaveCount(0);
  });
});
