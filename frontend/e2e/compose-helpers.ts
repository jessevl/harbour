/**
 * @file compose-helpers.ts
 * @description Steps the compose specs share: starting a reply (it opens inline at the foot of the thread) to Wil's play date from the mail bar, typing the seed's text into the Slate body, reading what the server holds (drafts, the outbox) and putting it all back, since the seeded household is shared with the other specs. The server's clock sits on the seed's Monday (HARBOUR_NOW), and the page's clock is pinned after the app has loaded.
 */
import AxeBuilder from '@axe-core/playwright';
import { expect, type APIRequestContext, type Page } from '@playwright/test';
import { adminToken, pinClock } from './test-config';

export const TEXT_LINES = ['Hi Wil,', '', 'Saturday works! Nina can come at 14:00, and I’ll pick her up around 17:00. She’ll bring her drawing things for Linde.', '', 'Jelle'];

export async function auth(request: APIRequestContext) {
  return { Authorization: await adminToken(request) };
}

/** Opens Wil's play date and starts a reply from the bar; waits for the compose screen. */
export async function startReply(page: Page): Promise<void> {
  // Reply again resumes a reply draft in progress, so a specimen starts from none (what an earlier spec left behind).
  const headers = await auth(page.request);
  const old: Array<{ id: string; kind: string }> = await (await page.request.get('/api/mail/drafts', { headers })).json();
  for (const draft of old) if (draft.kind === 'reply' || draft.kind === 'reply-all') await page.request.delete(`/api/mail/drafts/${draft.id}`, { headers });
  await page.getByRole('searchbox', { name: 'Search mail' }).fill('Play date');
  await page.keyboard.press('Enter');
  await page.getByRole('region', { name: 'Search results' }).getByRole('button', { name: /Play date Saturday/ }).first().click();
  await expect(page.getByTestId('thread-subject')).toContainText('Play date');
  await page.getByRole('button', { name: /^Reply( all)? to / }).first().click();
  await expect(page.getByTestId('inline-compose')).toBeVisible();
  await expect(page.getByTestId('recipient').first()).toBeVisible();
}

/** Types the lines where the cursor is (the top of the body, above the quoted original). */
export async function typeBody(page: Page, lines: readonly string[]): Promise<void> {
  // A reply opens with the cursor above the quoted original.
  await page.getByTestId('compose-body').focus();
  for (const [i, line] of lines.entries()) {
    if (i > 0) await page.keyboard.press('Enter');
    if (line !== '') await page.keyboard.type(line);
  }
}

/** Replaces the To chips with the de Vries home, as the seed does ("The de Vries home · Wil, Silke"). */
export async function toTheHome(page: Page): Promise<void> {
  const to = page.getByTestId('field-to');
  for (const remove of await to.getByRole('button', { name: /^Remove / }).all()) await remove.click();
  await to.getByRole('combobox').fill('de vr');
  await page.getByRole('option', { name: /^The de Vries home/ }).click();
  await expect(to.getByTestId('recipient')).toContainText('The de Vries home');
  await expect(to.getByTestId('recipient')).toContainText('Wil, Silke');
}

export async function serious(page: Page): Promise<string[]> {
  await page.evaluate(() => document.fonts.ready);
  const results = await new AxeBuilder({ page }).analyze();
  return results.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical').map((v) => `${v.id}: ${v.help} (${v.nodes.map((n) => n.target.join(' ')).join('; ')})`);
}

/** Drafts that were not there before the test and the outbox are put back. */
export async function putBack(request: APIRequestContext, keep: ReadonlySet<string>): Promise<void> {
  const headers = await auth(request);
  const outbox: Array<{ id: string }> = await (await request.get('/api/mail/outbox', { headers })).json();
  for (const row of outbox) await request.delete(`/api/mail/outbox/${row.id}`, { headers });
  const drafts: Array<{ id: string }> = await (await request.get('/api/mail/drafts', { headers })).json();
  for (const draft of drafts) if (!keep.has(draft.id)) await request.delete(`/api/mail/drafts/${draft.id}`, { headers });
}

export async function draftIds(request: APIRequestContext): Promise<Set<string>> {
  const drafts: Array<{ id: string }> = await (await request.get('/api/mail/drafts', { headers: await auth(request) })).json();
  return new Set(drafts.map((d) => d.id));
}

/** Reloads the page: the session token expires before the seed's Monday, so the clock goes back to now for the load and is pinned again once the app is up. A reply written in place does not survive a reload (the draft does: `reopenDraft`). */
export async function reloadUnpinned(page: Page): Promise<void> {
  await page.clock.setSystemTime(new Date());
  await page.reload();
  await expect(page.getByTestId('pane')).toBeVisible();
  await pinClock(page);
}

/** Opens the first draft from Drafts: on a desktop it opens in the compose window. */
export async function reopenDraft(page: Page): Promise<void> {
  await page.getByTestId('pane').getByRole('link', { name: /^Drafts [0-9]/ }).click();
  await page.getByTestId('draft-row').first().getByRole('button').click();
  await expect(page.getByTestId('compose')).toBeVisible();
  await expect(page.getByTestId('compose')).toHaveAttribute('data-variant', 'window');
}

/** The id of the draft the test made: the one that was not there before. */
export async function newDraftId(request: APIRequestContext, keep: ReadonlySet<string>): Promise<string> {
  const ids = [...(await draftIds(request))].filter((id) => !keep.has(id));
  if (ids.length !== 1) throw new Error(`expected one new draft, found ${ids.length}`);
  return ids[0] ?? '';
}

/** A picture on the clipboard, as a screenshot paste gives it: a PNG file and no text. */
export async function pastePicture(page: Page, name: string, width: number, height: number): Promise<void> {
  await page.getByTestId('compose-body').evaluate(
    async (el, spec) => {
      const canvas = document.createElement('canvas');
      canvas.width = spec.width;
      canvas.height = spec.height;
      const ctx = canvas.getContext('2d');
      if (ctx) {
        ctx.fillStyle = '#2b6cb0';
        ctx.fillRect(0, 0, spec.width, spec.height);
      }
      const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/png'));
      if (!blob) throw new Error('no picture');
      const dt = new DataTransfer();
      dt.items.add(new File([blob], spec.name, { type: 'image/png' }));
      el.dispatchEvent(new InputEvent('beforeinput', { inputType: 'insertFromPaste', dataTransfer: dt, bubbles: true, cancelable: true }));
    },
    { name, width, height },
  );
}
