/**
 * @file mail-sent-trash.spec.ts
 * @description Mail in a real browser against the seeded backend: Delete and Move to Trash from Sent really move the mail (row menu and the `v` menu; Trash holds it after a reload) and Sent's menus offer no "Back to Inbox" and no Inbox chips for mail that never was in the Inbox; the `?` sheet's columns each start with a heading; a school's reply button says the whole name; on a phone the open thread's action bar is on top of the foot fade with every label, on a long thread at several scroll positions, the list's header band is opaque with a hairline at every scroll offset, Drafts has one visible heading, and a new mail or a reply has the cursor in it. Mail the spec filed in Sent is deleted for good at the end.
 */
import { expect, test, type APIRequestContext, type Page } from '@playwright/test';
import { auth } from './compose-helpers';
import { openMail, openThread, rowOf } from './mail-open';

test.describe.configure({ mode: 'serial' });

/** Files a mail Jelle "sent" in the fake Sent folder. */
async function fileInSent(request: APIRequestContext, subject: string): Promise<void> {
  const res = await request.post('/api/fake/mail/deliver', { headers: await auth(request), data: { from: 'jelle@harbour.test', fromName: 'Jelle', to: 'koos@bakker.example', subject, body: 'Sent from the spec.', folder: 'Sent' } });
  expect(res.status()).toBe(204);
  // Only the Inbox is watched; the other folders are read at the next sync, so ask for it.
  const accounts = (await (await request.get('/api/mail/accounts', { headers: await auth(request) })).json()) as Array<{ id: string; address: string }>;
  const mine = accounts.find((a) => a.address === 'jelle@harbour.test');
  expect(mine).toBeDefined();
  await request.post(`/api/mail/accounts/${mine?.id ?? ''}/sync`, { headers: await auth(request) });
}

/** Deletes the spec's mails for good (a message already in Trash is deleted). */
async function purge(request: APIRequestContext, subjects: string[]): Promise<void> {
  const headers = await auth(request);
  for (const box of ['sent', 'trash']) {
    const list = (await (await request.get(`/api/mail/boxes/${box}`, { headers })).json()) as { threads?: Array<{ id: string; subject: string }> };
    for (const row of list.threads ?? []) {
      if (!subjects.some((s) => row.subject.startsWith(s))) continue;
      const detail = (await (await request.get(`/api/mail/threads/${row.id}`, { headers })).json()) as { messages: Array<{ id: string }> };
      const ids = detail.messages.map((m) => m.id);
      await request.post('/api/mail/messages/trash', { headers, data: { ids } });
      if (box === 'sent') await request.post('/api/mail/messages/trash', { headers, data: { ids } });
    }
  }
}

const gotoBox = async (page: Page, name: RegExp): Promise<void> => {
  await page.getByTestId('pane').getByRole('link', { name }).first().click();
};

test.describe('on a desktop', () => {
  test.use({ viewport: { width: 1440, height: 900 } });
  const SUBJECTS = ['Note sent by menu', 'Note sent by key'];
  test.afterAll(async ({ request }) => purge(request, SUBJECTS));

  test('Delete in Sent moves the mail to Trash (row menu and V), and Sent offers no Back to Inbox', async ({ page, request }) => {
    for (const s of SUBJECTS) await fileInSent(request, s);
    await openMail(page);
    await gotoBox(page, /^Sent/);
    const byMenu = rowOf(page, 'Note sent by menu');
    await expect(byMenu.first()).toBeVisible({ timeout: 30_000 });

    // Mail that never was in the Inbox has no way back to it, and no Inbox or Updates choice.
    await byMenu.first().click({ button: 'right' });
    const menu = page.getByRole('menu').last();
    await expect(menu.getByRole('menuitem', { name: 'Delete' })).toBeVisible();
    await expect(menu.getByRole('menuitem', { name: 'Back to Inbox' })).toHaveCount(0);
    await expect(menu.getByRole('menuitem', { name: 'Archive' })).toHaveCount(0);
    await menu.getByRole('menuitem', { name: 'Delete' }).click();
    await expect(page.getByTestId('toast').last()).toContainText('Moved to Trash');
    await expect(byMenu).toHaveCount(0);

    // With the thread open: V opens Move (Trash in it, no Inbox or Updates choice, no Back to Inbox button).
    const byKey = rowOf(page, 'Note sent by key');
    await openThread(page, 'Note sent by key');
    await expect(page.getByRole('button', { name: 'Back to Inbox' })).toHaveCount(0);
    await page.keyboard.press('v');
    const move = page.getByTestId('move-menu');
    await expect(move).toBeVisible();
    await expect(move.getByText('Show in', { exact: true })).toHaveCount(0);
    await move.getByRole('menuitem', { name: 'Trash' }).click();
    await expect(page.getByTestId('toast').last()).toContainText('Moved to Trash');
    await expect(byKey).toHaveCount(0);

    // After a reload Sent no longer lists them and Trash does.
    await page.reload();
    await expect(page.getByTestId('thread-list')).toBeVisible();
    await gotoBox(page, /^Sent/);
    await expect(page.getByTestId('thread-row').first()).toBeVisible();
    await expect(rowOf(page, /Note sent by/)).toHaveCount(0);
    await gotoBox(page, /^Trash/);
    await expect(rowOf(page, 'Note sent by menu')).toBeVisible();
    await expect(rowOf(page, 'Note sent by key')).toBeVisible();
  });

  test('a mail in the Archive does offer Back to Inbox', async ({ page }) => {
    await openMail(page);
    await gotoBox(page, /^Archive/);
    const row = page.getByTestId('thread-row').first();
    if ((await row.count()) === 0) test.skip(true, 'the seeded Archive is empty');
    await row.click({ button: 'right' });
    await expect(page.getByRole('menu').last().getByRole('menuitem', { name: 'Back to Inbox' })).toBeVisible();
  });

  test('the ? sheet starts every column with a heading and repeats it where a group continues', async ({ page }) => {
    await openMail(page);
    await page.keyboard.press('?');
    const sheet = page.getByTestId('shortcuts-sheet');
    await expect(sheet).toBeVisible();
    const columns = sheet.getByTestId('shortcut-column');
    expect(await columns.count()).toBeGreaterThanOrEqual(2);
    const tops: number[] = [];
    for (const column of await columns.all()) {
      const first = column.locator('section').first();
      await expect(first.getByRole('heading')).toBeVisible();
      tops.push(Math.round((await first.getByRole('heading').boundingBox())?.y ?? -1));
    }
    // The columns line up under the same top edge.
    expect(new Set(tops).size).toBe(1);
    await page.screenshot({ path: 'test-results/r11-help.png' });
  });

  test('a school reply says the school, not "De"', async ({ page }) => {
    await openMail(page);
    await openThread(page, 'School year 2026-2027');
    await expect(page.getByRole('button', { name: 'Reply to De Rozenhoek school' }).first()).toBeVisible();
    await expect(page.getByRole('button', { name: 'Reply to De', exact: true })).toHaveCount(0);
  });
});

test.describe('on a phone', () => {
  test.use({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });

  test('the open thread bar is above the foot fade, with every label, from top to bottom of a long thread', async ({ page }) => {
    await openMail(page);
    await page.getByTestId('thread-row').filter({ hasText: 'Car pool for football' }).first().tap();
    const bar = page.getByTestId('thread-actions');
    await expect(bar).toBeVisible();
    await expect(page.getByTestId('phone-edge-bottom')).toBeHidden();
    for (const y of [0, 150, 400, 900]) {
      await page.evaluate((top) => {
        for (const el of document.querySelectorAll<HTMLElement>('*')) if (el.scrollHeight > el.clientHeight + 50 && ['auto', 'scroll'].includes(getComputedStyle(el).overflowY)) el.scrollTop = top;
      }, y);
      await page.waitForTimeout(150);
      for (const label of ['Archive', 'Snooze', 'Move', 'Star', 'Reply', 'More']) {
        const tab = bar.getByRole('button', { name: label });
        await expect(tab).toBeVisible();
        const box = await tab.boundingBox();
        expect(box).not.toBeNull();
        // The thing on top at the label's own place is the bar's button, not a fade over it.
        const onTop = await tab.evaluate((el, at) => {
          const hit = document.elementFromPoint(at.x, at.y);
          return hit !== null && el.contains(hit);
        }, { x: (box?.x ?? 0) + (box?.width ?? 0) / 2, y: (box?.y ?? 0) + (box?.height ?? 0) - 10 });
        expect(onTop).toBe(true);
      }
      const look = await bar.evaluate((el) => {
        const own = getComputedStyle(el);
        const fade = document.querySelector('[data-testid="thread-bar-fade"]');
        return { alpha: own.backgroundColor, z: Number(own.zIndex), fadeZ: Number(fade ? getComputedStyle(fade).zIndex : 99), opacity: own.opacity };
      });
      expect(look.opacity).toBe('1');
      expect(look.fadeZ).toBeLessThan(look.z);
      // 97 % of the paper colour: no more than 3 % of what lies behind.
      expect(look.alpha).toMatch(/0\.9[5-9]|^rgb\(/);
    }
    await expect(bar.getByText('Archive', { exact: true })).toBeVisible();
  });

  test('the list header band is on the header\'s translucent, blurred material with a hairline at every scroll offset', async ({ page }) => {
    await openMail(page);
    for (const y of [1, 30, 70, 120, 220, 400]) {
      await page.evaluate((top) => {
        const list = document.querySelector('[data-testid="thread-list"]');
        if (list) list.scrollTop = top;
      }, y);
      await page.waitForTimeout(120);
      const band = await page.getByTestId('phone-edge-top').evaluate((el) => {
        const s = getComputedStyle(el);
        const head = document.querySelector('.fr-phead');
        return { opacity: s.opacity, bg: s.backgroundColor, blur: s.backdropFilter, headBg: head ? getComputedStyle(head).backgroundColor : '', mask: s.maskImage || s.webkitMaskImage || 'none', line: s.borderBottomWidth, bar: el.getBoundingClientRect().height };
      });
      expect(band.opacity).toBe('1');
      // The header row's own material (Frameer's bar), so the two read as one surface; rows pass under it blurred.
      expect(band.bg).toBe(band.headBg);
      expect(band.bg).toMatch(/0\.9\d?\)$/);
      expect(band.blur).toContain('blur(');
      expect(band.mask === 'none' || band.mask === '').toBe(true);
      expect(band.line).toBe('1px');
    }
  });

  test('Drafts has one visible heading', async ({ page }) => {
    await openMail(page);
    await page.goto('/mail/drafts');
    await expect(page.getByTestId('large-title')).toHaveText('Drafts');
    // The docked bar's title is always shown; it is not a heading: hidden from assistive tech while the large title is there, and left out of the count.
    await expect(page.getByTestId('phone-title')).toHaveAttribute('aria-hidden', 'true');
    const visible = await page.locator('#main').evaluate((main) => [...main.querySelectorAll('*')].filter((el) => el.children.length === 0 && (el.textContent ?? '').trim() === 'Drafts' && !el.closest('[data-testid="phone-header"]')).filter((el) => {
      const r = el.getBoundingClientRect();
      return r.width > 4 && r.height > 4 && el.checkVisibility({ opacityProperty: true, visibilityProperty: true });
    }).length);
    expect(visible).toBe(1);
  });

  test('a new mail has the cursor in To, and a reply has it in the text', async ({ page }) => {
    await openMail(page);
    await page.getByRole('button', { name: 'Write a mail' }).first().tap();
    await expect(page.getByTestId('compose')).toBeVisible();
    await expect.poll(() => page.evaluate(() => document.activeElement?.closest('[data-testid="field-to"]') !== null)).toBe(true);
    await page.goBack();
    await expect(page.getByTestId('thread-list')).toBeVisible();
    await page.getByTestId('thread-row').filter({ hasText: 'Can you take Tim to the dentist' }).first().tap();
    await page.getByRole('button', { name: /^Reply to / }).first().tap();
    await expect(page.getByTestId('compose-body')).toBeVisible();
    await expect.poll(() => page.evaluate(() => document.activeElement?.closest('[data-testid="compose-body"]') !== null)).toBe(true);
  });
});
