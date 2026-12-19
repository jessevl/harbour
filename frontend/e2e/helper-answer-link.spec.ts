/**
 * @file helper-answer-link.spec.ts
 * @description The e-mailed answer link end to end on the real seeded backend (no stubbed answer API): Opa Hans is a contact of the Family book (no account) whose card holds an address, so Jelle's pick-up ask to him is e-mailed from the Home mailbox; the spec reads that mail from the fake outbox (`/api/fake/mail/outbox`), follows its Yes link to the answer page, answers once, and a second visit says the question is already answered. Wednesday's pick-up is put back afterwards.
 */
import { expect, test } from '@playwright/test';
import { get, send } from './care-helpers';
import { clearPickUp } from './helper-helpers';
import { adminToken } from './test-config';

test.describe.configure({ mode: 'serial' });
test.use({ storageState: { cookies: [], origins: [] } });

interface Sent {
  box: string;
  rcpt: string[];
  raw: string;
}

test('Opa Hans answers the e-mailed link once, and the second visit is spent', async ({ page, request }) => {
  try {
    await clearPickUp(request);
    const contacts = await get<Array<{ id: string; name: string }>>(request, '/api/care/contacts');
    const hans = contacts.find((p) => p.name === 'Opa Hans');
    if (!hans) throw new Error('the seed has no Opa Hans');
    const day = await get<{ handoffs: Array<{ legs: string[]; time: string }> }>(request, '/api/care/day?date=2026-11-11');
    const open = day.handoffs.find((h) => h.time === '16:45');
    if (!open) throw new Error('Wednesday has no 16:45 pick-up');
    // Earlier specs may have mailed Hans asks of their own (answered or withdrawn since, so their links are spent): only a mail sent after this ask counts.
    const headers = { Authorization: await adminToken(request) };
    const toHans = async () => ((await (await request.get('/api/fake/mail/outbox', { headers })).json()) as Sent[]).filter((m) => m.rcpt.some((r) => r.toLowerCase() === 'hans@verbeek.example'));
    const before = (await toHans()).length;
    await send(request, 'POST', '/api/care/asks', { to: [hans.id], kind: 'handoff', legs: open.legs });

    // The ask is mailed to the address on his card; the notice sits in the fake outbox with its answer links.
    let mailed: Sent | undefined;
    await expect
      .poll(
        async () => {
          const sent = await toHans();
          mailed = sent.length > before ? sent[sent.length - 1] : undefined;
          return mailed !== undefined;
        },
        { timeout: 20_000 },
      )
      .toBe(true);
    const unfolded = (mailed?.raw ?? '').replace(/=\r?\n/g, '').replace(/=3D/gi, '=');
    const yes = /https?:\/\/[^\s"<>]*\/answer\/([A-Za-z0-9_-]+)\?a=yes/.exec(unfolded);
    expect(yes, 'the mail holds a Yes link').not.toBeNull();
    const token = yes?.[1] ?? '';

    await page.goto(`/answer/${token}?a=yes`);
    await expect(page.getByTestId('answer-page')).toContainText('Jelle asks');
    await expect(page.getByTestId('answer-page')).toContainText('pick up');
    await page.getByRole('button', { name: 'Yes' }).click();
    await expect(page.getByRole('heading', { name: 'Thank you' })).toBeVisible();

    await page.goto(`/answer/${token}?a=yes`);
    await expect(page.getByRole('heading', { name: 'This question is already answered' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Yes' })).toHaveCount(0);
  } finally {
    await clearPickUp(request);
  }
});
