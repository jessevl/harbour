/**
 * @file composeLocal.test.ts
 * @description The open draft's copy on the device (composeSave + deviceDrafts, here with the copy held in memory): a change is kept 250 ms later; the copy goes once the server acknowledged that exact version, and stays when the save fails or when more was typed meanwhile; opening the draft again brings back a copy newer than the server's and saves it; when the server's draft changed meanwhile the field-by-field merge runs (with its notice); a copy the server already holds, or a discarded draft's copy, is removed; recovery at start opens the draft that has unsaved text and forgets the rest.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ClientResponseError } from 'pocketbase';
import type { Draft } from '@/api/composeTypes';
import type { LocalDraft } from '@/sync/mail/deviceDrafts';
import { recoverDrafts } from './draftRecovery';
import { useComposeStore } from './composeStore';

const api = vi.hoisted(() => ({
  getDraft: vi.fn(),
  listFrom: vi.fn(),
  saveDraft: vi.fn(),
  listDrafts: vi.fn(),
  listOutbox: vi.fn(),
  discardDraft: vi.fn(),
  subscribeDraftVersions: vi.fn(),
}));
const kept = vi.hoisted(() => new Map<string, unknown>());
vi.mock('@/api/composeApi', () => api);
vi.mock('@/api/mailApi', () => ({ subscribeMail: vi.fn() }));
vi.mock('@frameer/components', () => ({ toastError: vi.fn() }));
vi.mock('@/sync/mail/deviceDrafts', () => ({
  keepLocalDraft: (id: string, local: unknown) => Promise.resolve(void kept.set(id, structuredClone(local))),
  loadLocalDraft: (id: string) => Promise.resolve(kept.get(id)),
  dropLocalDraft: (id: string) => Promise.resolve(void kept.delete(id)),
  localDraftIds: () => Promise.resolve([...kept.keys()]),
}));

const body = (text: string) => ({ text, html: `<p>${text}</p>` });
const draft: Draft = { id: 'd1', account: 'home', thread: '', kind: 'new', to: [], cc: [], bcc: [], subject: 'Saturday', body: body('Hi'), attachments: [], savedAt: '', providerSavedAt: '', version: 1, writer: 'jelle', savedBy: 'jelle' };
const store = () => useComposeStore.getState();
const copy = () => kept.get('d1') as LocalDraft | undefined;

async function open(server: Draft = draft) {
  api.getDraft.mockResolvedValue(server);
  await store().open('d1');
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  kept.clear();
  api.listFrom.mockResolvedValue([]);
  api.listDrafts.mockResolvedValue([]);
  api.listOutbox.mockResolvedValue([]);
  api.subscribeDraftVersions.mockReturnValue(() => undefined);
  useComposeStore.setState({ draft: null, status: 'idle', save: 'saved', conflict: null, uploads: [], sending: false, sendError: '' });
});
afterEach(async () => {
  api.saveDraft.mockResolvedValue({ status: 'saved', draft });
  await store().close();
  vi.useRealTimers();
});

describe('keeping the draft on the device', () => {
  it('keeps a change 250 ms later and removes it once the server has that version', async () => {
    await open();
    api.saveDraft.mockResolvedValue({ status: 'saved', draft: { ...draft, subject: 'Sunday', version: 2 } });
    store().edit({ subject: 'Sunday' });
    expect(copy()).toBeUndefined();
    await vi.advanceTimersByTimeAsync(300);
    expect(copy()).toMatchObject({ fields: { subject: 'Sunday' }, version: 1 });
    await vi.advanceTimersByTimeAsync(400);
    expect(store().save).toBe('saved');
    expect(copy()).toBeUndefined();
  });

  it('keeps it while the save fails, and when more was typed than the server acknowledged', async () => {
    await open();
    api.saveDraft.mockRejectedValue(new Error('503'));
    store().edit({ subject: 'Sunday' });
    await vi.advanceTimersByTimeAsync(700);
    expect(store().save).toBe('failed');
    expect(copy()?.fields.subject).toBe('Sunday');

    let release: () => void = () => undefined;
    api.saveDraft.mockImplementation(() => new Promise((resolve) => (release = () => resolve({ status: 'saved', draft: { ...draft, subject: 'Sunday', version: 2 } }))));
    await vi.advanceTimersByTimeAsync(2100);
    store().edit({ subject: 'Monday' });
    release();
    await vi.advanceTimersByTimeAsync(10);
    expect(store().save).toBe('dirty');
    expect(copy()).toMatchObject({ fields: { subject: 'Monday' }, version: 2 });
  });

  it('removes the copy of a discarded draft and when the person chooses to lose the text', async () => {
    await open();
    api.saveDraft.mockRejectedValue(new Error('503'));
    store().edit({ subject: 'Sunday' });
    await vi.advanceTimersByTimeAsync(700);
    expect(copy()).toBeDefined();
    await store().forgetUnsaved();
    await store().close();
    expect(copy()).toBeUndefined();

    await open();
    store().edit({ subject: 'Again' });
    await vi.advanceTimersByTimeAsync(300);
    expect(copy()).toBeDefined();
    await store().discard({ quiet: true });
    expect(copy()).toBeUndefined();
  });
});

describe('opening a draft with a copy on the device', () => {
  const local = (fields: Partial<Draft>, version = 1): LocalDraft => ({ fields: { ...draft, ...fields }, version, base: { server: draft, local: draft } });

  it('brings back text the server does not have and saves it', async () => {
    kept.set('d1', local({ body: body('Typed before the reload') }));
    api.saveDraft.mockResolvedValue({ status: 'saved', draft: { ...draft, body: body('Typed before the reload'), version: 2 } });
    await open();
    expect(store().draft?.body.text).toBe('Typed before the reload');
    expect(store().save).toBe('dirty');
    await vi.advanceTimersByTimeAsync(700);
    expect(api.saveDraft.mock.calls[0]?.[1]).toMatchObject({ body: { text: 'Typed before the reload' }, version: 1 });
    expect(store().save).toBe('saved');
    expect(copy()).toBeUndefined();
  });

  it('forgets a copy the server already holds', async () => {
    kept.set('d1', local({}));
    await open();
    expect(store().save).toBe('saved');
    await vi.advanceTimersByTimeAsync(10);
    expect(copy()).toBeUndefined();
    expect(api.saveDraft).not.toHaveBeenCalled();
  });

  it('merges field by field when the server’s draft changed meanwhile, with the usual notice', async () => {
    kept.set('d1', local({ subject: 'Mine', body: body('My words') }));
    const server = { ...draft, subject: 'Theirs', body: body('Mila’s words'), version: 3, savedBy: 'mila' };
    api.saveDraft.mockResolvedValue({ status: 'saved', draft: { ...server, version: 4 } });
    await open(server);
    expect(store().draft?.subject).toBe('Theirs');
    expect(store().draft?.body.text).toBe('Mila’s words');
    expect(store().conflict).toMatchObject({ by: 'mila', fields: ['subject', 'body'], showing: 'theirs' });
    await vi.advanceTimersByTimeAsync(10);
    expect(copy()).toBeUndefined();
  });

  it('keeps this device’s field where the server changed another one', async () => {
    kept.set('d1', local({ body: body('My words') }));
    const server = { ...draft, subject: 'Theirs', version: 3 };
    api.saveDraft.mockResolvedValue({ status: 'saved', draft: { ...server, body: body('My words'), version: 4 } });
    await open(server);
    expect(store().draft).toMatchObject({ subject: 'Theirs', body: { text: 'My words' } });
    expect(store().conflict).toBeNull();
    await vi.advanceTimersByTimeAsync(700);
    expect(api.saveDraft.mock.calls[0]?.[1]).toMatchObject({ subject: 'Theirs', body: { text: 'My words' }, version: 3 });
  });
});

describe('recovery at start', () => {
  it('opens the draft that holds unsaved text and forgets the ones the server has or lost', async () => {
    const local = (fields: Partial<Draft>) => ({ fields: { ...draft, ...fields }, version: 1, base: { server: draft, local: draft } });
    kept.set('gone', local({}));
    kept.set('same', local({}));
    kept.set('d1', local({ subject: 'Unsaved' }));
    api.getDraft.mockImplementation((id: string) => (id === 'gone' ? Promise.reject(new ClientResponseError({ status: 404, response: {} })) : Promise.resolve({ ...draft, id })));
    const open = vi.fn();
    expect(await recoverDrafts(open)).toBe('d1');
    expect(open).toHaveBeenCalledWith('d1');
    expect(kept.has('same')).toBe(false);
    expect(kept.has('gone')).toBe(false);
    expect(kept.has('d1')).toBe(true);
  });
});
