/**
 * @file dnd.spec.ts
 * @description Drag and drop across the app against the seeded household, with the real mouse: a thread onto a folder of the sidebar (and the hint pill), onto the Inbox's Updates row and from Updates onto its Back link (the toast offers "Always for this sender"), onto Archive with Undo; a thread onto the rail's Calendar button, which unfolds a month after 400 ms, then onto a day, which opens the calendar's new-event panel as an all-day event from the mail, and Create gives an event whose origin line reads "From a mail"; a contact onto the rail's Mail button, which starts a mail to them; a chip from To to Cc; a dinner onto another day, which swaps the two. Every change is put back, since the seed is shared with the other specs.
 */
import { expect, test, type Locator, type Page } from '@playwright/test';
import { auth, putBack } from './compose-helpers';
import { openWeek } from './calendar-helpers';
import { openMail, openUpdates, rowOf } from './mail-open';
import { listMeals, restoreMeals, setMeal } from './meal-helpers';
import { openSignedIn } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ viewport: { width: 1440, height: 920 } });

/** Picks `from` up and carries it over `to`, with a pause on the way so a hover that waits (the rail's month) can fire. */
async function carry(page: Page, from: Locator, to: Locator, { rest = 0, drop = true }: { rest?: number; drop?: boolean } = {}): Promise<void> {
  if (drop && rest === 0) {
    await from.dragTo(to);
    return;
  }
  await from.scrollIntoViewIfNeeded();
  await page.waitForTimeout(500);
  await from.hover();
  await page.mouse.down();
  await to.hover();
  if (rest > 0) await page.waitForTimeout(rest);
  if (drop) await page.mouse.up();
}

test('a thread dropped on a folder of the sidebar moves there; the hint pill says where, and the thread goes back', async ({ page }) => {
  await openMail(page);
  const pane = page.getByTestId('pane');
  await pane.getByRole('button', { name: /^Jelle/ }).click();
  await pane.getByRole('button', { name: 'New folder' }).click();
  await pane.getByRole('textbox', { name: 'Name of the new folder' }).fill('Dropped here');
  await pane.getByRole('button', { name: 'Make' }).click();
  const folder = pane.getByRole('link', { name: /^Dropped here/ });
  await expect(folder).toBeVisible();

  await openUpdates(page);
  const row = rowOf(page, 'Your parcel has shipped');
  await carry(page, row, folder, { drop: false });
  await expect(page.getByTestId('drop-hint')).toHaveText('Move to Dropped here');
  await expect(row).toHaveAttribute('data-drag-source', 'true');
  await page.mouse.up();
  await expect(page.getByText('Moved to Dropped here')).toBeVisible();
  await expect(rowOf(page, 'Your parcel has shipped')).toHaveCount(0);

  await folder.click();
  await expect(rowOf(page, 'Your parcel has shipped')).toBeVisible();
  // Put the seed back: the thread to the Inbox by dropping it on Inbox, then the folder away.
  await carry(page, rowOf(page, 'Your parcel has shipped'), pane.getByRole('link', { name: 'Inbox', exact: true }).first());
  await expect(rowOf(page, 'Your parcel has shipped')).toHaveCount(0);
  await page.getByTestId('folder-head').getByRole('button', { name: 'Delete' }).click();
  await page.getByRole('button', { name: 'Delete the folder' }).click();
  await expect(page).toHaveURL(/\/mail\/inbox$/);
  await openUpdates(page);
  await expect(rowOf(page, 'Your parcel has shipped')).toBeVisible();
});

test('a thread dropped on Back leaves Updates for the Inbox, one dropped on the Updates row goes back, and the toast offers "Always for this sender"', async ({ page }) => {
  await openMail(page);
  await openUpdates(page);
  const row = rowOf(page, 'Your ticket for Saturday');
  const back = page.getByRole('link', { name: 'Back to the Inbox' });
  await carry(page, row, back, { drop: false });
  await expect(page.getByTestId('drop-hint')).toHaveText('Show in the Inbox');
  await page.mouse.up();
  await expect(page.getByText('Shown in the Inbox')).toBeVisible();
  await expect(page.getByRole('button', { name: 'Always for this sender' })).toBeVisible();
  await expect(row).toHaveCount(0);
  // Put it back by hand, the same way: from the Inbox onto its Updates row.
  await back.click();
  await expect(row).toHaveAttribute('data-chip', '');
  // The toast sits over the lower rows: it goes first, so the drag starts on the row.
  await page.getByTestId('toast').getByRole('button', { name: 'Dismiss' }).click();
  await expect(page.getByTestId('toast')).toHaveCount(0);
  await carry(page, row, page.getByTestId('updates-row'));
  await expect(page.getByText('Shown under Updates')).toBeVisible();
  await expect(row).toHaveCount(0);
  await openUpdates(page);
  await expect(row).toHaveAttribute('data-chip', 'updates');
});

test('a thread dropped on Archive is archived, with Undo', async ({ page }) => {
  await openMail(page);
  const pane = page.getByTestId('pane');
  await carry(page, rowOf(page, 'Idris turns 8!'), pane.getByRole('link', { name: 'Archive', exact: true }));
  await expect(page.getByText('Archived', { exact: true })).toBeVisible();
  await expect(rowOf(page, 'Idris turns 8!')).toHaveCount(0);
  await page.getByRole('button', { name: 'Undo' }).click();
  await expect(rowOf(page, 'Idris turns 8!')).toBeVisible();
});

test('a thread dropped on the rail’s Calendar button unfolds a month; a day opens the new-event panel from the mail, and Create keeps its origin', async ({ page }) => {
  await openMail(page);
  const calendar = page.getByRole('navigation', { name: 'Sections' }).getByRole('link', { name: 'Calendar', exact: true });
  await carry(page, rowOf(page, 'Sports day on Friday'), calendar, { rest: 700, drop: false });
  const month = page.getByTestId('rail-month');
  await expect(month).toBeVisible();
  const day = month.locator('[data-day="2026-11-11"]');
  const box = await day.boundingBox();
  if (!box) throw new Error('no day');
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2, { steps: 8 });
  await expect(page.getByTestId('drop-hint')).toHaveText('Make an event on Wed 11 Nov');
  await page.mouse.up();

  await expect(page).toHaveURL(/\/calendar/);
  const panel = page.getByRole('form', { name: 'New event, all details' });
  await expect(panel).toBeVisible();
  await expect(panel.getByRole('textbox', { name: 'Title' })).toHaveValue(/Sports day on Friday/);
  await expect(panel.getByRole('button', { name: 'Add time' })).toBeVisible();
  // Nothing is made until Create.
  await panel.getByRole('button', { name: 'Create event' }).click();
  const block = page.getByRole('button', { name: 'Sports day on Friday 13 November', exact: true });
  await expect(block).toBeVisible();
  await block.click();
  await expect(page.getByTestId('event-panel').getByTestId('origin-line')).toHaveText(/^From a mail/);
  // A delete has Undo instead of a question.
  await page.getByRole('button', { name: 'Delete event' }).click();
  await expect(block).toHaveCount(0);
});

test('a contact dropped on the rail’s Mail button starts a mail to them; a chip moves from To to Cc', async ({ page, request }) => {
  const keep = new Set((await (await request.get('/api/mail/drafts', { headers: await auth(request) })).json() as Array<{ id: string }>).map((d) => d.id));
  try {
    await openSignedIn(page, '/contacts');
    const mail = page.getByRole('navigation', { name: 'Sections' }).getByRole('link', { name: 'Mail', exact: true });
    const mila = page.getByTestId('contacts-pane').getByRole('link', { name: /^Our household/ });
    await mila.click();
    const person = page.locator('li[draggable="true"]').first();
    await expect(person).toBeVisible();
    await carry(page, person, mail);
    await expect(page.getByTestId('compose')).toBeVisible();
    const to = page.getByTestId('field-to');
    await expect(to.getByTestId('recipient')).toHaveCount(1);

    await page.getByTestId('compose').getByRole('button', { name: 'Cc', exact: true }).click();
    const cc = page.getByTestId('field-cc');
    await carry(page, to.getByTestId('recipient'), cc);
    await expect(cc.getByTestId('recipient')).toHaveCount(1);
    await expect(to.getByTestId('recipient')).toHaveCount(0);
  } finally {
    await putBack(request, keep);
  }
});

test('a dinner dropped on another day swaps the two', async ({ page, request }) => {
  const kept = await listMeals(request);
  try {
    await setMeal(request, '2026-11-09', { date: '2026-11-09', dish: 'Pasta', anyone: true });
    await setMeal(request, '2026-11-10', { date: '2026-11-10', dish: 'Soup', anyone: true });
    await openWeek(page);
    await carry(page, page.getByRole('button', { name: 'Dinner Pasta, change' }), page.getByRole('button', { name: 'Dinner Soup, change' }), { drop: false });
    await expect(page.getByTestId('drop-hint')).toHaveText('Swap with Tue 10 Nov');
    await page.mouse.up();
    await expect.poll(async () => (await listMeals(request)).find((m) => m.date === '2026-11-09')?.dish).toBe('Soup');
    await expect.poll(async () => (await listMeals(request)).find((m) => m.date === '2026-11-10')?.dish).toBe('Pasta');
  } finally {
    await restoreMeals(request, kept, ['2026-11-09', '2026-11-10']);
  }
});
