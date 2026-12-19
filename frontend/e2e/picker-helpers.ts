/**
 * @file picker-helpers.ts
 * @description Steps the specs share to drive Frameer's date and time fields as a person does: open the day field, go to the year and month, press the day; type a time and leave the field. The pickers are not native inputs, so `fill` on them does nothing.
 * Used by: the Care, helper, sitter and compose specs.
 */
import type { Locator, Page } from '@playwright/test';

const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];

/**
 * Picks `iso` in the day field whose button starts with `name`, looked up inside `scope`. In a range, picking the first end moves on to the second with its popover already open: pass `opened` for that second pick.
 */
export async function pickDay(page: Page, scope: Locator, name: string, iso: string, opened = false): Promise<void> {
  if (!opened) await scope.getByRole('button', { name: new RegExp(`^${name.replace(/[()]/g, (paren) => `\\${paren}`)}`) }).click();
  const panel = page.getByRole('dialog', { name, exact: true }).last();
  const [year, month] = iso.split('-').map(Number) as [number, number];
  const title = panel.locator('button[aria-expanded]').first();
  const here = (await title.textContent()) ?? '';
  if (!here.includes(String(year))) {
    await title.click();
    await panel.getByRole('button', { name: String(year), exact: true }).click();
  }
  // The grid names each day in full, as in "Monday 9 November 2026".
  const label = new Date(`${iso}T12:00:00Z`).toLocaleDateString('en-GB', { weekday: 'long', day: 'numeric', month: 'long', year: 'numeric', timeZone: 'UTC' }).replace(',', '');
  for (let i = 0; i < 14; i += 1) {
    const cell = panel.getByRole('button', { name: label, exact: true });
    if (await cell.count()) {
      await cell.click();
      await panel.waitFor({ state: 'detached' }).catch(() => undefined);
      return;
    }
    const text = (await title.textContent()) ?? '';
    const at = MONTHS.findIndex((m) => text.includes(m));
    await panel.getByRole('button', { name: at < month - 1 ? 'Next month' : 'Previous month' }).click();
  }
  throw new Error(`The day ${iso} is not in the picker ${name}`);
}

/** Types a time into the time field labelled `label` and leaves it. */
export async function typeTime(scope: Locator, label: string, time: string): Promise<void> {
  const input = scope.getByLabel(label, { exact: true });
  await input.fill(time);
  await input.blur();
}
