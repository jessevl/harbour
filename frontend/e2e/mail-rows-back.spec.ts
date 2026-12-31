/**
 * @file mail-rows-back.spec.ts
 * @description Mail in a real browser against the seeded backend: a row with no preview has no blank third line and the hover buttons take the time's place without touching any text; a thread that is archived is gone from the screen (row and pane) in the press's own frame; archiving from a row's hover button leaves the next row's button under a mouse that did not move, and the archived row does not come back for a moment; on a phone Back from a thread leaves the list exactly where it was (search field, scroll), a newsletter has one quiet line for pictures and trackers and Unsubscribe on the sender's line, and the reply's formatting bar is one row without a divider at its end.
 */
import { expect, test, type Page } from '@playwright/test';
import { openMail, openThread, openUpdates, rowOf } from './mail-open';

test.describe.configure({ mode: 'serial' });

/** Whether two boxes share any area. */
const overlap = (a: { x: number; y: number; width: number; height: number }, b: { x: number; y: number; width: number; height: number }) =>
  a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height;

test.describe('desktop rows', () => {
  test.use({ viewport: { width: 1440, height: 900 } });

  test('a row is up to three lines, shorter without a preview, and the hover buttons never touch its text', async ({ page }) => {
    await openMail(page);
    const rows = page.getByTestId('thread-row');
    const bare = rowOf(page, 'Can you take Tim to the dentist');
    const full = rows.first();
    const bareHeight = (await bare.boundingBox())?.height ?? 0;
    const fullHeight = (await full.boundingBox())?.height ?? 0;
    expect(bareHeight).toBeGreaterThan(0);
    // Comfortable: who, the subject, then the preview on its own line; a row without a preview has no blank third line.
    expect(bareHeight).toBeLessThan(fullHeight);
    expect(fullHeight).toBeLessThanOrEqual(76);
    for (const row of [full, bare]) {
      await row.hover();
      const buttons = await row.getByTestId('row-flags').boundingBox();
      expect(buttons).not.toBeNull();
      const texts = await row.locator('a span span, a span b').evaluateAll((els) =>
        els
          .filter((el) => el.children.length === 0 && (el.textContent ?? '').trim() !== '' && !el.hasAttribute('data-time'))
          .map((el) => {
            const range = document.createRange();
            range.selectNodeContents(el);
            const r = range.getBoundingClientRect();
            // What shows: a truncated line's range runs on past its ellipsis, so cut it at every box that clips it on the way up to the link.
            let left = r.left;
            let right = r.right;
            for (let box: Element | null = el; box && box.tagName !== 'A'; box = box.parentElement) {
              if (getComputedStyle(box).overflowX === 'visible') continue;
              const clip = box.getBoundingClientRect();
              left = Math.max(left, clip.left);
              right = Math.min(right, clip.right);
            }
            // The glyphs, not the line box: a line of 18 px holds text about 12 px tall.
            return { text: el.textContent ?? '', x: left, y: r.y + 3, width: right - left, height: r.height - 6 };
          })
          // A part cut off whole (a preview past the ellipsis) shows nothing to touch.
          .filter((t) => t.width > 0),
      );
      expect(texts.length).toBeGreaterThan(0);
      for (const t of texts) expect(overlap(t, buttons as never), `${t.text} reaches the buttons`).toBe(false);
    }
  });

  test('two rows archived in a row without moving the mouse, and neither comes back', async ({ page }) => {
    await openMail(page);
    const rows = page.getByTestId('thread-row');
    const ids = await rows.evaluateAll((els) => els.slice(0, 2).map((el) => el.getAttribute('data-thread') ?? ''));
    // A slow provider, slower for the second: the list read again after the first still holds the second.
    await page.route('**/api/mail/threads/*/archive', async (route) => {
      await new Promise((resolve) => setTimeout(resolve, route.request().url().includes(ids[1] ?? '-') ? 2000 : 600));
      await route.continue();
    });
    // Every time a row that had left is drawn again is written down.
    await page.evaluate((watched) => {
      const w = window as unknown as { back: string[] };
      w.back = [];
      const gone = new Set<string>();
      const look = () => {
        for (const id of watched) {
          const shown = document.querySelector(`[data-thread="${id}"]:not([data-leaving])`) !== null;
          if (!shown) gone.add(id);
          else if (gone.has(id)) w.back.push(id);
        }
      };
      new MutationObserver(look).observe(document.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['data-leaving'] });
    }, ids);
    await rows.first().hover();
    const box = await rows.first().getByRole('button', { name: /^Archive/ }).boundingBox();
    if (!box) throw new Error('no Archive button on the hovered row');
    await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
    const last = page.waitForResponse((r) => r.url().includes(`${ids[1]}/archive`));
    // Only presses from here on: the mouse does not move.
    for (const [at, id] of ids.entries()) {
      const tray = page.locator(`[data-thread="${id}"]`).getByTestId('row-flags');
      await expect(tray, `the buttons of row ${at + 1}`).toBeVisible();
      await page.mouse.down();
      await page.mouse.up();
      await expect(page.locator(`[data-thread="${id}"]:not([data-leaving])`)).toHaveCount(0);
    }
    await expect(rows.first().getByTestId('row-flags')).toBeVisible();
    await last;
    await page.waitForTimeout(500);
    expect(await page.evaluate(() => (window as unknown as { back: string[] }).back)).toEqual([]);
    // Put them back, for the specs after this one.
    await page.evaluate(async (threads) => {
      const token = (JSON.parse(localStorage.getItem('harbour-auth') ?? '{}') as { token?: string }).token ?? '';
      for (const id of threads) await fetch(`/api/mail/threads/${id}/unarchive`, { method: 'POST', headers: { Authorization: token, 'Content-Type': 'application/json' }, body: '{}' });
    }, ids);
    for (const id of ids) await expect(page.locator(`[data-thread="${id}"]`)).toHaveCount(1);
  });

  test('archiving the open thread takes its row and its pane off the screen at once', async ({ page }) => {
    await openMail(page);
    await openUpdates(page);
    await openThread(page, 'Newsletter November');
    await expect(page.getByRole('button', { name: 'Archive' }).first()).toBeVisible();
    // Watch the very next frame after the key: the row and the pane are hidden before the page has opened the next thread.
    const id = (await rowOf(page, 'Newsletter November').first().getAttribute('data-thread')) ?? '';
    await page.evaluate((thread) => {
      (window as unknown as { gone: Promise<{ row: boolean; pane: boolean }> }).gone =
        new Promise<{ row: boolean; pane: boolean }>((resolve) => {
          addEventListener(
            'keydown',
            () => {
              requestAnimationFrame(() =>
                requestAnimationFrame(() => {
                  const el = document.querySelector(`[data-testid=thread-row][data-thread="${thread}"]`);
                  const row = el === null || el.hasAttribute('data-leaving');
                  const pane = document.querySelector('[data-testid=thread-pane][data-leaving]') !== null || !(document.querySelector('[data-testid=thread-subject]')?.textContent ?? '').includes('Newsletter November');
                  resolve({ row, pane });
                }),
              );
            },
            { once: true, capture: true },
          );
        });
    }, id);
    await page.keyboard.press('e');
    expect(await page.evaluate(() => (window as unknown as { gone: Promise<unknown> }).gone)).toEqual({ row: true, pane: true });
    await expect(page.getByTestId('toast').filter({ hasText: 'Archived' })).toBeVisible();
    await page.keyboard.press('z');
    await expect(rowOf(page, 'Newsletter November')).toBeVisible();
  });
});

test.describe('phone', () => {
  test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });

  async function searchTop(page: Page): Promise<number> {
    return Math.round((await page.getByRole('searchbox', { name: 'Search mail' }).boundingBox())?.y ?? -1);
  }

  test('Back from a thread leaves the list where it was', async ({ page }) => {
    await openMail(page);
    const before = await searchTop(page);
    await page.getByTestId('thread-list').evaluate((el) => {
      el.scrollTop = 300;
    });
    await expect.poll(() => page.getByTestId('thread-list').evaluate((el) => el.scrollTop)).toBe(300);
    await page.getByTestId('thread-row').nth(4).tap();
    await expect(page.getByTestId('thread-subject')).toBeAttached();
    await page.goBack();
    await expect(page.getByTestId('phone-thread')).toHaveCount(0);
    expect(await page.getByTestId('thread-list').evaluate((el) => el.scrollTop)).toBe(300);
    await page.getByTestId('thread-list').evaluate((el) => {
      el.scrollTop = 0;
    });
    await expect.poll(() => searchTop(page)).toBe(before);
  });

  test('a newsletter has the pictures and trackers in one quiet line and Unsubscribe on the sender line', async ({ page }) => {
    await openMail(page);
    await openUpdates(page);
    await rowOf(page, 'Newsletter November').tap();
    const line = page.getByTestId('image-bar');
    await expect(line).toHaveText(/Pictures off · 1 tracker blocked · Show/);
    await expect(page.getByText(/Harbour removed/)).toHaveCount(0);
    const unsubscribe = page.getByTestId('unsubscribe-line');
    const head = await page.getByTestId('thread-head').boundingBox();
    const slot = await unsubscribe.boundingBox();
    expect(head && slot && slot.y >= head.y && slot.y + slot.height <= head.y + 60).toBe(true);
  });

  test('the reply bar is one row with no divider', async ({ page }) => {
    await openMail(page);
    await rowOf(page, 'Idris turns 8').tap();
    await page.getByRole('button', { name: 'Reply', exact: true }).first().tap();
    const bar = page.getByTestId('compose-toolbar');
    await expect(bar).toBeVisible();
    await expect(bar).toHaveAttribute('data-narrow', 'true');
    const tops = await bar.locator('button').evaluateAll((els) => [...new Set(els.map((el) => Math.round(el.getBoundingClientRect().top)))]);
    expect(tops).toHaveLength(1);
    expect(await bar.locator('span.w-px').count()).toBe(0);
    await expect(page.getByRole('button', { name: 'More formatting' })).toBeVisible();
  });
});
