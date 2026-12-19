/**
 * @file mailSelect.test.ts
 * @description The pure part of Mail: the who line ("Koos, you, Mila"), Today / This week / Earlier, the time a row shows, the image bar state, how folds a conversation, the names of boxes and chips, the end of a list, the folders a thread moves to, and the list operations behind the optimistic Archive.
 */
import { describe, expect, it } from 'vitest';
import { CHIPS, type MailFolder, type MessageBody, type MessageRow, type Participant, type ThreadRow } from '@/api/mailTypes';
import { boxLabel, boxPath, boxView, boxViewLabel, canMoveHome, boxOf, chipLabel, chipWhere, isUpdates, updatesNew, updatesSenders, folderLabel, foldThread, groupRows, insertThread, listEnd, messageWhen, moreMessagesLabel, moveTargets, neighbour, noticeLine, recipientsLine, replyAudience, rowTime, shortName, shortParticipant, subjectOf, threadPath, withoutThread } from './mailSelect';

const who = (name: string, me = false): Participant => ({ name, address: `${name.toLowerCase()}@example.org`, me, card: '', hue: null });

function row(id: string, over: Partial<ThreadRow> = {}): ThreadRow {
  return {
    id,
    account: 'a1',
    subject: id,
    who: id,
    participants: [],
    count: 1,
    unread: false,
    lastDate: '2026-11-09T08:12:00+01:00',
    snippet: '',
    chip: '',
    chipManual: false,
    inbox: true,
    folders: ['inbox'],
    hasAttachments: false,
    findings: { offered: 0, accepted: 0, kinds: [], line: '' },
    muted: false,
    draft: false,
    flagged: false,
    home: false,
    snoozedUntil: '',
    woke: false,
    ...over,
  };
}

function message(id: string, over: Partial<MessageRow> = {}): MessageRow {
  return { id, messageId: `<${id}>`, from: who('Koos'), to: [], cc: [], date: '2026-11-02T20:14:00+01:00', snippet: '', seen: true, flagged: false, answered: false, folder: 'inbox', attachments: [], findings: [], ...over };
}

describe('sections and times', () => {
  const today = '2026-11-09';
  it('groups newest-first rows under Today, This week and Earlier, and drops empty ones', () => {
    const sections = groupRows([row('a'), row('b', { lastDate: '2026-11-09T07:40:00+01:00' }), row('c', { lastDate: '2026-11-06T20:00:00+01:00' }), row('d', { lastDate: '2026-11-02T09:00:00+01:00' })], today);
    expect(sections.map((s) => [s.label, s.rows.map((r) => r.id)])).toEqual([
      ['Today', ['a', 'b']],
      ['Earlier', ['c', 'd']],
    ]);
  });

  it('counts a Monday morning mail as today and Sunday as earlier; a Wednesday mail on a Friday is this week', () => {
    expect(groupRows([row('x', { lastDate: '2026-11-11T08:00:00+01:00' })], '2026-11-13')[0]?.label).toBe('This week');
    expect(groupRows([row('x', { lastDate: '2026-11-08T20:00:00+01:00' })], today)[0]?.label).toBe('Earlier');
  });

  it('shows the clock today, the weekday this week and the date before that', () => {
    expect(rowTime('2026-11-09T08:12:00+01:00', today)).toBe('08:12');
    expect(rowTime('2026-11-13T09:00:00+01:00', '2026-11-13')).toBe('09:00');
    expect(rowTime('2026-11-11T09:00:00+01:00', '2026-11-13')).toBe('Wed');
    expect(rowTime('2026-11-02T09:00:00+01:00', today)).toBe('2 Nov');
    expect(messageWhen('2026-11-09T08:12:00+01:00', today)).toBe('today 08:12');
    expect(messageWhen('2026-11-03T08:05:00+01:00', today)).toBe('Tue 3 Nov, 08:05');
  });
});

describe('noticeLine', () => {
  const body = (remote: number, blocked: boolean, pixels = 0, links = 0): Pick<MessageBody, 'images' | 'trackers'> => ({ images: { remote, blocked, sender: 'info@rozenhoek.example' }, trackers: { pixels, links } });
  it('has no line without remote pictures and trackers', () => {
    expect(noticeLine(body(0, false), 'De Rozenhoek')).toBeNull();
  });
  it('is one line of plain words with a Show button for blocked pictures', () => {
    expect(noticeLine(body(3, true, 1), 'De Rozenhoek')).toEqual({ text: 'Pictures off \u00b7 1 tracker blocked', action: { text: 'Show', label: 'Show pictures from De Rozenhoek', address: 'info@rozenhoek.example', allow: true } });
    expect(noticeLine(body(1, true), '')).toMatchObject({ text: 'Pictures off', action: { label: 'Show pictures from info@rozenhoek.example' } });
  });
  it('offers to hide shown pictures again', () => {
    expect(noticeLine(body(4, false, 1, 2), 'De Rozenhoek')).toMatchObject({ text: 'Pictures on \u00b7 3 trackers blocked', action: { text: 'Hide', allow: false } });
  });
  it('says the trackers alone, with no button', () => {
    expect(noticeLine(body(0, false, 0, 2), 'x')).toEqual({ text: '2 trackers blocked', action: null });
  });
});

describe('foldThread', () => {
  const ids = (list: Array<MessageRow | null>) => list.map((m) => m?.id ?? null);
  const make = (n: number) => Array.from({ length: n }, (_, i) => message(`m${i + 1}`));

  it('opens the only message', () => {
    expect(foldThread(make(1))).toMatchObject({ first: null, open: { id: 'm1' } });
  });
  it('lines every older message up to three', () => {
    const f = foldThread(make(3));
    expect([f.first?.id, f.before?.id, f.open?.id, f.hidden.length]).toEqual(['m1', 'm2', 'm3', 0]);
  });
  it('hides the middle of four or more behind "Show N more messages"', () => {
    const four = foldThread(make(4));
    expect(ids([four.first, ...four.hidden, four.before, four.open])).toEqual(['m1', 'm2', 'm3', 'm4']);
    expect(four.hidden.map((m) => m.id)).toEqual(['m2']);
    expect(moreMessagesLabel(four.hidden.length)).toBe('Show 1 more message');
    const five = foldThread(make(5));
    expect(five.hidden.map((m) => m.id)).toEqual(['m2', 'm3']);
    expect(moreMessagesLabel(2)).toBe('Show 2 more messages');
    expect(foldThread([])).toEqual({ first: null, hidden: [], before: null, open: null });
  });
});

describe('boxes, chips and the end of a list', () => {
  it('names the boxes and chips and reads a box from the path', () => {
    expect(['inbox', 'sent', 'archive', 'spam', 'trash'].map((b) => boxLabel(boxOf(b)))).toEqual(['Inbox', 'Sent', 'Archive', 'Spam', 'Trash']);
    expect(boxOf('needs-you')).toBe('inbox');
    expect(boxOf(undefined)).toBe('inbox');
    expect(CHIPS.map(chipLabel)).toEqual(['Inbox', 'Updates']);
    expect(CHIPS.map(chipWhere)).toEqual(['in the Inbox', 'under Updates']);
  });
  it('reads /mail/updates as the Inbox’s Updates and gives each list its path and name', () => {
    expect(boxView('updates')).toEqual({ kind: 'box', box: 'inbox', chip: 'updates' });
    expect(boxView('inbox')).toEqual({ kind: 'box', box: 'inbox', chip: 'inbox' });
    expect(boxView('sent')).toEqual({ kind: 'box', box: 'sent', chip: 'inbox' });
    expect(boxView(undefined)).toEqual({ kind: 'box', box: 'inbox', chip: 'inbox' });
    expect(isUpdates(boxView('updates'))).toBe(true);
    expect(isUpdates(boxView('inbox'))).toBe(false);
    expect(isUpdates({ kind: 'folder' })).toBe(false);
    expect(boxPath(boxView('updates'))).toBe('/mail/updates');
    expect(boxPath(boxView('archive'))).toBe('/mail/archive');
    expect(boxViewLabel(boxView('updates'))).toBe('Updates');
    expect(boxViewLabel(boxView('inbox'))).toBe('Inbox');
    expect(threadPath(boxView('updates'), 't1')).toBe('/mail/updates/t1');
    expect(threadPath(boxView('inbox'), 't1')).toBe('/mail/inbox/t1');
  });
  it('says the Updates row’s senders once each and its new count', () => {
    expect(updatesSenders([{ who: 'PostNL' }, { who: 'Bol.com' }, { who: ' PostNL ' }, { who: '' }])).toBe('PostNL, Bol.com');
    expect(updatesNew(12)).toBe('12 new');
    expect(updatesNew(0)).toBe('');
  });
  it('ends a list in plain words, without counts', () => {
    expect(listEnd({ kind: 'box', box: 'inbox', chip: 'inbox' }, false).title).toBe('That’s everything in your Inbox');
    expect(listEnd({ kind: 'box', box: 'inbox', chip: 'updates' }, true).title).toBe('Nothing under Updates');
    expect(listEnd({ kind: 'box', box: 'inbox', chip: 'updates' }, false).detail).toContain('Rules');
    expect(listEnd({ kind: 'box', box: 'archive', chip: 'inbox' }, false).title).toBe('That’s everything in Archive');
    expect(listEnd({ kind: 'folder' }, true).title).toBe('Nothing in this folder');
  });
  it('opens a thread under its box or its folder', () => {
    expect(threadPath({ kind: 'box', box: 'spam' }, 't1')).toBe('/mail/spam/t1');
    expect(threadPath({ kind: 'folder', folder: 'f1' }, 't1')).toBe('/mail/folders/f1/t1');
  });
});

describe('subjectOf', () => {
  it('calls a mail without a subject "(No subject)", and keeps any other as it is', () => {
    expect(subjectOf('')).toBe('(No subject)');
    expect(subjectOf('   ')).toBe('(No subject)');
    expect(subjectOf('Sports day')).toBe('Sports day');
  });
});

describe('moveTargets', () => {
  const folder = (id: string, account: string, role: MailFolder['role'], path: string): MailFolder => ({ id, account, path, name: path.split('/').pop() ?? path, role, indexed: true, count: 0, parent: '' });
  it('offers the account’s Archive and own folders, not the Inbox, Sent, Drafts, Spam or Trash, nor another account’s', () => {
    const folders = [folder('i', 'a', 'inbox', 'INBOX'), folder('z', 'a', '', 'Zoo'), folder('s', 'a', 'sent', 'Sent'), folder('ar', 'a', 'archive', 'Archive'), folder('sc', 'a', '', 'School'), folder('j', 'a', 'junk', 'Junk'), folder('o', 'b', '', 'Other')];
    expect(moveTargets(folders, 'a').map((f) => f.id)).toEqual(['ar', 'sc', 'z']);
  });
  it('calls the Inbox "Inbox" and other folders by their name', () => {
    expect(folderLabel({ role: 'inbox', name: 'INBOX' })).toBe('Inbox');
    expect(folderLabel({ role: '', name: 'School' })).toBe('School');
  });
});

describe('recipients', () => {
  it('says who a message went to', () => {
    expect(recipientsLine([who('Jelle', true), who('Mila Vos')])).toBe('you and Mila');
    expect(recipientsLine([who('Koos'), who('Jelle', true), who('Mila')])).toBe('Koos, you and Mila');
    expect(recipientsLine([])).toBe('');
  });
});

describe('the optimistic Archive', () => {
  const rows = [row('a'), row('b'), row('c')];
  it('takes a row out and remembers where it was', () => {
    const out = withoutThread(rows, 'b');
    expect(out.rows.map((r) => r.id)).toEqual(['a', 'c']);
    expect([out.index, out.row?.id]).toEqual([1, 'b']);
    expect(withoutThread(rows, 'zz')).toMatchObject({ index: -1, row: null });
  });
  it('puts it back at its place, once', () => {
    const out = withoutThread(rows, 'b');
    const back = insertThread(out.rows, out.row ?? row('b'), out.index);
    expect(back.map((r) => r.id)).toEqual(['a', 'b', 'c']);
    expect(insertThread(back, row('b'), 0).map((r) => r.id)).toEqual(['a', 'b', 'c']);
    expect(insertThread([], row('b'), 5).map((r) => r.id)).toEqual(['b']);
  });
  it('moves J and K along the list and stays at its ends', () => {
    expect(neighbour(rows, 'a', 1)).toBe('b');
    expect(neighbour(rows, 'c', 1)).toBe('c');
    expect(neighbour(rows, 'a', -1)).toBe('a');
    expect(neighbour(rows, null, 1)).toBe('a');
    expect(neighbour([], null, 1)).toBeNull();
  });
});

describe('canMoveHome', () => {
  const accounts = [{ home: false }, { home: true }];
  it('is offered for mail of a personal account when there is a Home mailbox', () => {
    expect(canMoveHome({ home: false, folders: ['inbox'] }, accounts)).toBe(true);
    expect(canMoveHome({ home: false, folders: ['archive', 'sent'] }, accounts)).toBe(true);
    expect(canMoveHome({ home: false, folders: [] }, accounts)).toBe(true);
  });
  it('is not offered without a Home mailbox, for a Home thread, or for mail that stays (Sent, Drafts, Trash, Spam)', () => {
    expect(canMoveHome({ home: false, folders: ['inbox'] }, [{ home: false }])).toBe(false);
    expect(canMoveHome({ home: true, folders: ['inbox'] }, accounts)).toBe(false);
    for (const role of ['sent', 'drafts', 'trash', 'junk']) expect(canMoveHome({ home: false, folders: [role] }, accounts)).toBe(false);
    expect(canMoveHome({ home: false, folders: ['sent', 'trash'] }, accounts)).toBe(false);
  });
});

describe('replyAudience', () => {
  it('answers the sender only, and offers everyone on the mail for Reply all', () => {
    const m = { from: who('Koos'), to: [who('Jelle', true)], cc: [who('Mila')] };
    expect(replyAudience(m)).toEqual({ reply: 'Koos', all: 'Koos and Mila' });
  });
  it('has no Reply all when no one else is on the mail', () => {
    expect(replyAudience({ from: who('Koos'), to: [who('Jelle', true)], cc: [] })).toEqual({ reply: 'Koos', all: '' });
  });
  it('answers a mail the person sent to its recipients, as mail clients do', () => {
    const m = { from: who('Jelle', true), to: [who('Koos')], cc: [who('Mila')] };
    expect(replyAudience(m)).toEqual({ reply: 'Koos', all: 'Koos and Mila' });
  });
  it('names a person once', () => {
    const m = { from: who('Koos'), to: [who('Jelle', true), who('Koos')], cc: [who('Mila'), who('Mila')] };
    expect(replyAudience(m).all).toBe('Koos and Mila');
  });
});

describe('shortName: a first name only for a person', () => {
  it('cuts a person to the first name and keeps anything else whole', () => {
    expect(shortName('Koos Bakker')).toBe('Koos');
    expect(shortName('Jan de Vries')).toBe('Jan');
    expect(shortName('Marieke van der Berg')).toBe('Marieke');
    expect(shortName('De Rozenhoek school')).toBe('De Rozenhoek school');
    expect(shortName('De Rozenhoek nieuwsbrief')).toBe('De Rozenhoek nieuwsbrief');
    expect(shortName('Gemeente Utrecht')).toBe('Gemeente Utrecht');
    expect(shortName('VV Parkland')).toBe('VV Parkland');
    expect(shortName('Rail')).toBe('Rail');
    expect(shortName('Koos')).toBe('Koos');
    expect(shortName('')).toBe('');
  });

  it('trusts the contacts for a name that is a person there, unless it carries an organisation word', () => {
    expect(shortName('Oma Truus de Wit-Smit', true)).toBe('Oma');
    expect(shortName('Dr. Visser tandarts', true)).toBe('Dr. Visser tandarts');
    expect(shortName('De Rozenhoek school', true)).toBe('De Rozenhoek school');
    expect(shortName('Tante Els', false)).toBe('Tante');
  });

  it('names a participant: you, the short name, or the whole address', () => {
    const p = (name: string, over: Partial<Participant> = {}): Participant => ({ name, address: 'x@y.test', me: false, card: '', hue: null, ...over });
    expect(shortParticipant(p('Koos Bakker'))).toBe('Koos');
    expect(shortParticipant(p('De Rozenhoek school'))).toBe('De Rozenhoek school');
    expect(shortParticipant(p('', { address: 'koos.bakker@x.test' }))).toBe('koos.bakker@x.test');
    expect(shortParticipant(p('Jelle Vlaar', { me: true }))).toBe('you');
    expect(recipientsLine([p('De Rozenhoek school'), p('Jan de Vries'), p('Jelle', { me: true })])).toBe('De Rozenhoek school, Jan and you');
    expect(replyAudience({ from: p('De Rozenhoek school'), to: [p('Jelle', { me: true })], cc: [] }).reply).toBe('De Rozenhoek school');
  });
});
