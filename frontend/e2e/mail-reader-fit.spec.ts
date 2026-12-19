/**
 * @file mail-reader-fit.spec.ts
 * @description The phone's reader in a real browser against the seeded backend: an HTML mail runs to the screen's edges; a newsletter built at a fixed 600 px is scaled down until it fits whole (no sideways scroll, nothing cut off); one built at 800 px stops at half size and its box scrolls sideways to show the rest.
 */
import { expect, test, type Page } from '@playwright/test';
import { auth } from './compose-helpers';
import { openMail, openThread } from './mail-open';

test.use({ viewport: { width: 390, height: 844 } });

/** A newsletter laid out at a fixed width: a banner, three fixed tiles in a row and a paragraph. */
function newsletter(width: number, title: string): string {
  const tile = Math.round((width - 80) / 3);
  const tiles = ['Sports day', 'Concert', 'Library'].map((t) => `<td width="${tile}"><div style="width:${tile}px;height:100px;background:#c9b8a6">${t}</div></td>`).join('');
  return `<table width="${width}" cellpadding="0" cellspacing="0" style="width:${width}px"><tr><td style="padding:24px;font:bold 26px Arial">${title}</td></tr><tr><td style="padding:0 24px"><table cellspacing="8"><tr>${tiles}</tr></table></td></tr><tr><td style="padding:16px 24px;font:16px Arial">The dates for December, the concert and a look back at sports day.</td></tr></table>`;
}

async function deliver(page: Page, width: number, subject: string): Promise<void> {
  const res = await page.request.post('/api/fake/mail/deliver', { headers: await auth(page.request), data: { to: 'jelle@harbour.test', from: 'koos@bakker.example', fromName: 'Koos Bakker', subject, body: 'The newsletter.', html: newsletter(width, subject) } });
  expect(res.status()).toBe(204);
}

/** The frame's box and what the measure script did inside the frame. */
async function fit(page: Page) {
  const box = page.getByTestId('message-frame-box');
  await expect(box).toBeVisible();
  // The script has reported once the frame left the server's estimate for the page's own height.
  await expect.poll(() => page.frameLocator('[data-testid="message-frame"]').locator('body').evaluate((b) => getComputedStyle(b).zoom)).not.toBe('1');
  return box.evaluate((el) => {
    const frame = el.querySelector('iframe');
    const r = el.getBoundingClientRect();
    return { left: Math.round(r.left), right: Math.round(window.innerWidth - r.right), scroll: el.scrollWidth - el.clientWidth, frame: Math.round(frame?.getBoundingClientRect().width ?? 0) };
  });
}

test('a 600 px newsletter fits the phone whole and runs to its edges; an 800 px one stops at half size and scrolls sideways', async ({ page }) => {
  const stamp = Date.now().toString(36);
  const narrow = `Fixed newsletter ${stamp}`;
  const wide = `Wide newsletter ${stamp}`;
  await openMail(page, 'light', { pin: false });
  await deliver(page, 600, narrow);
  await deliver(page, 800, wide);

  await expect(page.getByText(narrow).first()).toBeVisible({ timeout: 15_000 });
  await openThread(page, narrow);
  const first = await fit(page);
  // To the screen's edges, give or take the page's own 2 px, and nothing hidden past the right edge.
  expect(first.left).toBeLessThanOrEqual(4);
  expect(first.right).toBeLessThanOrEqual(4);
  expect(first.scroll).toBeLessThanOrEqual(1);
  const zoom = Number(await page.frameLocator('[data-testid="message-frame"]').locator('body').evaluate((b) => getComputedStyle(b).zoom));
  expect(zoom).toBeGreaterThan(0.5);
  expect(zoom).toBeLessThan(1);

  await page.goBack();
  await openThread(page, wide);
  const second = await fit(page);
  expect(second.scroll).toBeGreaterThan(10);
  expect(second.frame).toBeGreaterThan(390);
  await expect(page.frameLocator('[data-testid="message-frame"]').locator('body')).toHaveCSS('zoom', '0.5');
});
