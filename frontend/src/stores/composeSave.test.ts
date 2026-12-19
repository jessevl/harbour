/**
 * @file composeSave.test.ts
 * @description Saving through the compose store without a server: a stale save merges field by field (this device's change kept where the other side changed nothing, theirs taken where only they changed, theirs kept and this device's offered back where both changed the same field), a run of stale answers is never shown as "Saved", a failed save is tried again with backoff while Send stays usable, and a newer version announced by realtime is shown at once when nothing here waits to be saved.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { Draft } from '@/api/composeTypes';
import { useComposeStore } from './composeStore';

const api = vi.hoisted(() => ({
  getDraft: vi.fn(),
  listFrom: vi.fn(),
  saveDraft: vi.fn(),
  sendDraft: vi.fn(),
  undoSend: vi.fn(),
  listDrafts: vi.fn(),
  listOutbox: vi.fn(),
  discardDraft: vi.fn(),
  subscribeDraftVersions: vi.fn(),
}));
vi.mock('@/api/composeApi', () => api);
vi.mock('@/api/mailApi', () => ({ subscribeMail: vi.fn() }));
// The device's copy has its own tests (composeLocal.test.ts); real IndexedDB would wait on the fake timers here.
vi.mock('@/sync/mail/deviceDrafts', () => ({ keepLocalDraft: vi.fn().mockResolvedValue(undefined), loadLocalDraft: vi.fn().mockResolvedValue(undefined), dropLocalDraft: vi.fn().mockResolvedValue(undefined), localDraftIds: vi.fn().mockResolvedValue([]) }));
vi.mock('@frameer/components', () => ({ toastError: vi.fn() }));

const body = (text: string) => ({ text, html: `<p>${text}</p>` });
const draft: Draft = { id: 'd1', account: 'home', thread: '', kind: 'new', to: [], cc: [], bcc: [], subject: 'Saturday', body: body('Hi'), attachments: [], savedAt: '', providerSavedAt: '', version: 1, writer: 'jelle', savedBy: 'jelle' };
const store = () => useComposeStore.getState();
let announce: (versions: Record<string, number>) => void = () => undefined;

async function opened() {
  api.getDraft.mockResolvedValue(draft);
  api.listFrom.mockResolvedValue([]);
  api.listDrafts.mockResolvedValue([]);
  api.listOutbox.mockResolvedValue([]);
  await store().open('d1');
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  api.subscribeDraftVersions.mockImplementation((_account: string, fn: (v: Record<string, number>) => void) => {
    announce = fn;
    return () => undefined;
  });
  useComposeStore.setState({ draft: null, status: 'idle', save: 'saved', conflict: null, uploads: [], sending: false, sendError: '' });
});
afterEach(async () => {
  api.saveDraft.mockResolvedValue({ status: 'saved', draft });
  await store().close();
  vi.useRealTimers();
});

describe('a stale save', () => {
  it('sends this device’s fields again when the other side changed none of them (an attachment)', async () => {
    await opened();
    api.saveDraft
      .mockResolvedValueOnce({ status: 'stale', draft: { ...draft, version: 2, attachments: [{ id: 'a', name: 'map.pdf', type: 'application/pdf', size: 9 }] } })
      .mockResolvedValueOnce({ status: 'saved', draft: { ...draft, subject: 'Mine', version: 3 } });
    store().edit({ subject: 'Mine' });
    await vi.advanceTimersByTimeAsync(700);
    expect(api.saveDraft.mock.calls[1]?.[1]).toMatchObject({ subject: 'Mine', version: 2 });
    expect(store().draft?.attachments).toHaveLength(1);
    expect(store().conflict).toBeNull();
    expect(store().save).toBe('saved');
  });

  it('takes the field only the other side changed and keeps the one only this device changed', async () => {
    await opened();
    api.saveDraft
      .mockResolvedValueOnce({ status: 'stale', draft: { ...draft, subject: 'Saturday at 14:00', version: 2, savedBy: 'mila' } })
      .mockResolvedValueOnce({ status: 'saved', draft: { ...draft, subject: 'Saturday at 14:00', body: body('Hi Wil'), version: 3 } });
    store().setBody('Hi Wil', '<p>Hi Wil</p>');
    await vi.advanceTimersByTimeAsync(700);
    expect(api.saveDraft.mock.calls[1]?.[1]).toMatchObject({ subject: 'Saturday at 14:00', body: { text: 'Hi Wil' }, version: 2 });
    expect(store().draft?.subject).toBe('Saturday at 14:00');
    expect(store().conflict).toBeNull();
  });

  it('keeps the other person’s text where both changed it, opens the editor on it and offers this device’s back', async () => {
    await opened();
    const epoch = store().bodyEpoch;
    api.saveDraft.mockResolvedValueOnce({ status: 'stale', draft: { ...draft, body: body('Mila’s words'), version: 2, savedBy: 'mila' } });
    store().setBody('My words', '<p>My words</p>');
    await vi.advanceTimersByTimeAsync(700);
    // Nothing of this device's is left to send: the server's version stands, and it is not sent back.
    expect(api.saveDraft).toHaveBeenCalledTimes(1);
    expect(store().draft?.body.text).toBe('Mila’s words');
    expect(store().draft?.version).toBe(2);
    expect(store().bodyEpoch).toBe(epoch + 1);
    expect(store().save).toBe('saved');
    expect(store().conflict).toMatchObject({ by: 'mila', fields: ['body'], mine: { body: { text: 'My words' } }, showing: 'theirs' });

    // Show mine: this device's text comes back and is saved over hers, from her version.
    api.saveDraft.mockResolvedValueOnce({ status: 'saved', draft: { ...draft, body: body('My words'), version: 3 } });
    store().swapConflict();
    expect(store().draft?.body.text).toBe('My words');
    expect(store().bodyEpoch).toBe(epoch + 2);
    expect(store().conflict?.showing).toBe('mine');
    await vi.advanceTimersByTimeAsync(700);
    expect(api.saveDraft.mock.calls[1]?.[1]).toMatchObject({ body: { text: 'My words' }, version: 2 });
  });

  it('never says Saved after stale answers alone: it fails and tries again', async () => {
    await opened();
    let v = 1;
    api.saveDraft.mockImplementation(() => {
      v += 1;
      return Promise.resolve({ status: 'stale', draft: { ...draft, subject: `Theirs ${v}`, version: v } });
    });
    store().edit({ to: [{ name: 'Wil', address: 'wil@x.nl', card: '', home: '', members: [] }] });
    await vi.advanceTimersByTimeAsync(700);
    expect(store().save).toBe('failed');
    expect(api.saveDraft).toHaveBeenCalledTimes(4);
  });

  it('says Saved after a second stale answer only once a save went through', async () => {
    await opened();
    api.saveDraft
      .mockResolvedValueOnce({ status: 'stale', draft: { ...draft, version: 2 } })
      .mockResolvedValueOnce({ status: 'stale', draft: { ...draft, version: 3 } })
      .mockResolvedValueOnce({ status: 'saved', draft: { ...draft, subject: 'Mine', version: 4 } });
    store().edit({ subject: 'Mine' });
    await vi.advanceTimersByTimeAsync(700);
    expect(api.saveDraft.mock.calls[2]?.[1]).toMatchObject({ subject: 'Mine', version: 3 });
    expect(store().save).toBe('saved');
    expect(store().draft?.version).toBe(4);
  });
});

describe('a failed save', () => {
  it('is tried again after 2 and then 5 seconds, by itself', async () => {
    await opened();
    api.saveDraft.mockRejectedValueOnce(new Error('offline')).mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ status: 'saved', draft: { ...draft, subject: 'x', version: 2 } });
    store().edit({ subject: 'x' });
    await vi.advanceTimersByTimeAsync(700);
    expect(store().save).toBe('failed');
    await vi.advanceTimersByTimeAsync(2000);
    expect(api.saveDraft).toHaveBeenCalledTimes(2);
    expect(store().save).toBe('failed');
    await vi.advanceTimersByTimeAsync(4800);
    expect(api.saveDraft).toHaveBeenCalledTimes(2);
    await vi.advanceTimersByTimeAsync(300);
    expect(api.saveDraft).toHaveBeenCalledTimes(3);
    expect(store().save).toBe('saved');
  });

  it('does not stop Send: Send saves first and sends', async () => {
    await opened();
    api.saveDraft.mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce({ status: 'saved', draft: { ...draft, version: 2 } });
    api.sendDraft.mockResolvedValue({ outbox: 'o1', undoUntil: '', sendAt: null });
    store().edit({ to: [{ name: 'Wil', address: 'wil@x.nl', card: '', home: '', members: [] }] });
    await vi.advanceTimersByTimeAsync(700);
    expect(store().save).toBe('failed');
    expect(await store().send()).toBe(true);
    expect(api.sendDraft).toHaveBeenCalledWith('d1', 2, undefined);
  });

  it('saveNow says whether the server has everything', async () => {
    await opened();
    api.saveDraft.mockRejectedValue(new Error('offline'));
    store().edit({ subject: 'x' });
    expect(await store().saveNow()).toBe(false);
  });
});

describe('realtime', () => {
  it('shows a newer version saved elsewhere at once when nothing here waits', async () => {
    await opened();
    expect(api.subscribeDraftVersions).toHaveBeenCalledWith('home', expect.any(Function));
    const epoch = store().bodyEpoch;
    api.getDraft.mockResolvedValue({ ...draft, body: body('Mila wrote this'), version: 2 });
    announce({ d1: 2 });
    await vi.advanceTimersByTimeAsync(0);
    expect(store().draft?.body.text).toBe('Mila wrote this');
    expect(store().bodyEpoch).toBe(epoch + 1);

    // An older or equal version (this device's own save) asks for nothing.
    api.getDraft.mockClear();
    announce({ d1: 2, other: 9 });
    expect(api.getDraft).not.toHaveBeenCalled();
  });

  it('leaves the screen alone while there is something unsaved (the next save merges)', async () => {
    await opened();
    api.saveDraft.mockReturnValue(new Promise(() => undefined));
    store().edit({ subject: 'typing' });
    announce({ d1: 5 });
    expect(api.getDraft).toHaveBeenCalledTimes(1);
  });

  it('closes a draft sent or discarded elsewhere when nothing here would be lost', async () => {
    await opened();
    announce({ d1: 0 });
    expect(store().status).toBe('missing');
    expect(store().draft).toBeNull();
  });
});
