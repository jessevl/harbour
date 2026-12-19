/**
 * @file mail-invite.spec.ts
 * @description An invitation that arrives by mail on the real backend: an iMIP REQUEST is delivered to Jelle's fake mailbox while the server runs (`/api/fake/mail/deliver`), the sync worker files it and finds an invite finding, and its Accept button on the Mail screen (beside Maybe and Decline) puts the event in the calendar and sends the REPLY, which the fake outbox shows. Undo takes the event back.
 */
import { expect, test } from '@playwright/test';
import { finding, openMail, openThread } from './mail-open';
import { adminToken } from './test-config';

test.describe.configure({ mode: 'serial' });
test.setTimeout(90_000); // the REPLY waits out the send's Undo window

interface Thread {
  id: string;
  subject: string;
}
interface Finding {
  id: string;
  kind: string;
  invite?: { method: string; uid: string; title: string };
}

const UID = 'fake-invite-coffee-2027@organizer.example';
const SUBJECT = 'Invitation: Coffee with Ilse';
const ICS = [
  'BEGIN:VCALENDAR',
  'VERSION:2.0',
  'PRODID:-//Fake Organizer//EN',
  'METHOD:REQUEST',
  'BEGIN:VEVENT',
  `UID:${UID}`,
  'DTSTAMP:20261103T080000Z',
  'DTSTART;TZID=Europe/Amsterdam:20270310T150000',
  'DTEND;TZID=Europe/Amsterdam:20270310T160000',
  'SUMMARY:Coffee with Ilse',
  'SEQUENCE:0',
  'ORGANIZER;CN=Ilse:mailto:ilse@organizer.example',
  'ATTENDEE;PARTSTAT=NEEDS-ACTION;RSVP=TRUE;CN=Jelle:mailto:jelle@harbour.test',
  'END:VEVENT',
  'END:VCALENDAR',
].join('\r\n');

test('an invitation delivered by mail is accepted with its Accept button: the event lands in the calendar and the REPLY is sent', async ({ page, request }) => {
  const headers = { Authorization: await adminToken(request) };
  const delivered = await request.post('/api/fake/mail/deliver', {
    headers,
    data: { to: 'jelle@harbour.test', from: 'ilse@organizer.example', fromName: 'Ilse', subject: SUBJECT, body: 'Ilse invites you to coffee.', ics: ICS, method: 'REQUEST' },
  });
  expect(delivered.status()).toBe(204);

  // The worker files the mail and the finding appears on its thread.
  let found: Finding | undefined;
  let threadId = '';
  await expect
    .poll(
      async () => {
        const box: { threads: Thread[] } = await (await request.get('/api/mail/boxes/inbox', { headers })).json();
        const thread = box.threads.find((t) => t.subject === SUBJECT);
        if (!thread) return false;
        threadId = thread.id;
        const opened: { findings: Finding[] } = await (await request.get(`/api/mail/threads/${thread.id}`, { headers })).json();
        found = opened.findings.find((f) => f.kind === 'invite');
        return found !== undefined;
      },
      { timeout: 30_000 },
    )
    .toBe(true);
  expect(found?.invite).toMatchObject({ method: 'REQUEST', uid: UID, title: 'Coffee with Ilse' });
  const week = '/api/calendar/range?from=2027-03-08&to=2027-03-15&tz=Europe/Amsterdam';
  const summaries = async (): Promise<string[]> => {
    const body: { instances: Array<{ summary: string }> } = await (await request.get(week, { headers })).json();
    return body.instances.map((i) => i.summary);
  };
  expect(await summaries()).not.toContain('Coffee with Ilse');

  // Accept on the Mail screen: the finding's own button.
  await openMail(page, 'light', { pin: false });
  await openThread(page, SUBJECT);
  const invite = finding(page, 'Coffee with Ilse');
  await expect(invite.getByRole('button', { name: 'Maybe' })).toBeVisible();
  await expect(invite.getByRole('button', { name: 'Decline' })).toBeVisible();
  await invite.getByRole('button', { name: 'Accept' }).click();
  await expect(invite.getByRole('button', { name: 'Undo' })).toBeVisible();
  await expect.poll(summaries).toContain('Coffee with Ilse');

  // The REPLY reaches the organizer through the provider once the outbox job runs.
  await expect
    .poll(
      async () => {
        const outbox: Array<{ rcpt: string[]; raw: string }> = await (await request.get('/api/fake/mail/outbox', { headers })).json();
        const reply = outbox.find((m) => m.rcpt.includes('ilse@organizer.example'));
        const text = (reply?.raw ?? '').replace(/=\r?\n/g, '').replace(/=3D/gi, '=');
        return /METHOD:REPLY/.test(text) && /PARTSTAT=ACCEPTED/.test(text);
      },
      { timeout: 40_000 },
    )
    .toBe(true);

  // Undo takes the event back out.
  await invite.getByRole('button', { name: 'Undo' }).click();
  await expect.poll(summaries).not.toContain('Coffee with Ilse');

  // Put the Inbox back for the specs that share this backend and count its threads.
  expect((await request.post(`/api/mail/threads/${threadId}/archive`, { headers, data: {} })).status()).toBeLessThan(300);
});
