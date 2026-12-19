/**
 * @file draftMerge.test.ts
 * @description The merge of a stale save: a field only one side changed takes that side, a field both changed keeps the server's and gives this device's back as `mine`, the same change on both sides is no conflict, and the next base is the server's draft. Also the notice's words.
 */
import { describe, expect, it } from 'vitest';
import { conflictWhat, conflictWords, mergeDraft, type DraftFields } from './draftMerge';

const wil = { name: 'Wil', address: 'wil@example.org', card: '', home: '', members: [] };
const silke = { name: 'Silke', address: 'silke@example.org', card: '', home: '', members: [] };
const body = (text: string) => ({ text, html: `<p>${text}</p>` });
const start: DraftFields = { account: 'home', to: [wil], cc: [], bcc: [], subject: 'Saturday', body: body('Hi Wil') };
const base = { server: start, local: start };

describe('mergeDraft', () => {
  it('keeps this device’s change where the other side changed nothing, and takes theirs where only they changed', () => {
    const local = { ...start, body: body('Hi Wil, Saturday works') };
    const server = { ...start, subject: 'Saturday at 14:00' };
    const m = mergeDraft(base, local, server);
    expect(m.fields.body.text).toBe('Hi Wil, Saturday works');
    expect(m.fields.subject).toBe('Saturday at 14:00');
    expect(m.taken).toEqual(['subject']);
    expect(m.conflicts).toEqual([]);
  });

  it('keeps the server’s version of a field both changed and gives this device’s back', () => {
    const local = { ...start, body: body('Mine') };
    const server = { ...start, body: body('Mila’s') };
    const m = mergeDraft(base, local, server);
    expect(m.fields.body.text).toBe('Mila’s');
    expect(m.conflicts).toEqual(['body']);
    expect(m.mine.body?.text).toBe('Mine');
  });

  it('sees no conflict when both made the same change, even in other markup', () => {
    const local = { ...start, body: { text: 'Same words', html: '<p>Same words</p>' } };
    const server = { ...start, body: { text: 'Same  words', html: '<p>Same words<br></p>' } };
    const m = mergeDraft(base, local, server);
    expect(m.conflicts).toEqual([]);
    expect(m.taken).toEqual(['body']);
  });

  it('merges recipients as one field: both changing To keeps the server’s', () => {
    const m = mergeDraft(base, { ...start, to: [wil, silke] }, { ...start, to: [] });
    expect(m.fields.to).toEqual([]);
    expect(m.conflicts).toEqual(['to']);
  });

  it('moves the base to the server’s draft, keeping this device’s own form of what it still owns', () => {
    const local = { ...start, body: { text: 'Mine', html: '<p>Mine</p>' } };
    const server = { ...start, subject: 'New' };
    const m = mergeDraft({ server: { ...start, body: { text: 'Hi Wil', html: '<p>Hi Wil</p>' } }, local: start }, local, server);
    expect(m.base.server.subject).toBe('New');
    expect(m.base.local.subject).toBe('New');
    // The body is still this device's change against the new base.
    expect(m.base.local.body).toEqual(start.body);
  });
});

describe('conflict words', () => {
  it('names what both changed, once each', () => {
    expect(conflictWhat(['body'])).toBe('the text');
    expect(conflictWhat(['to', 'cc', 'subject', 'body'])).toBe('the recipients, the subject and the text');
  });

  it('says whose version is shown', () => {
    expect(conflictWords(['body'], 'Mila', 'theirs')).toBe('Mila changed the text of this draft at the same time, so Mila’s version is shown.');
    expect(conflictWords(['body'], 'Mila', 'mine')).toBe('Your version of the text is shown; it replaces Mila’s when it saves.');
    expect(conflictWords(['subject'], '', 'theirs')).toContain('on another device');
  });
});
