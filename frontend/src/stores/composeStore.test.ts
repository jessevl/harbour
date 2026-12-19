/**
 * @file composeStore.test.ts
 * @vitest-environment jsdom
 * @description The compose store without a server: a draft saves 600 ms after the last edit, Send flushes first and leaves the Undo toast ("Sent to Wil and Silke") for ten seconds, Undo gives back the draft to reopen, a failed send says why in Harbour's words and keeps the draft, Send refuses text that is not an address, Discard waits for its toast and Undo gives the draft back with its last words, files attach one after the other with their progress, and a refused start says what could not be started. Stale saves, retries and realtime are composeSave.test.ts.
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ClientResponseError } from 'pocketbase';
import type { Draft } from '@/api/composeTypes';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { invalidRecipient } from '@/lib/recipientText';
import { startFailedText, useComposeStore } from './composeStore';
import { useUndoToastStore } from './undoToastStore';

const api = vi.hoisted(() => ({
  getDraft: vi.fn(),
  listFrom: vi.fn(),
  saveDraft: vi.fn(),
  sendDraft: vi.fn(),
  undoSend: vi.fn(),
  listDrafts: vi.fn(),
  listOutbox: vi.fn(),
  discardDraft: vi.fn(),
  attachFile: vi.fn(),
  createDraft: vi.fn(),
  subscribeDraftVersions: vi.fn(() => () => undefined),
}));
vi.mock('@/api/composeApi', () => api);
vi.mock('@/api/mailApi', () => ({ subscribeMail: vi.fn() }));
// The device's copy has its own tests (composeLocal.test.ts); real IndexedDB would wait on the fake timers here.
vi.mock('@/sync/mail/deviceDrafts', () => ({ keepLocalDraft: vi.fn().mockResolvedValue(undefined), loadLocalDraft: vi.fn().mockResolvedValue(undefined), dropLocalDraft: vi.fn().mockResolvedValue(undefined), localDraftIds: vi.fn().mockResolvedValue([]) }));
const toasts = vi.hoisted(() => ({ toastError: vi.fn() }));
vi.mock('@frameer/components', () => toasts);

const wil = { name: 'Wil de Vries', address: 'wil@example.org', card: '', home: '', members: [] };
const home = { name: 'The de Vries home', address: '', card: '', home: 'urn:uuid:1', members: [{ name: 'Wil de Vries', address: 'wil@example.org', role: 'parent' }, { name: 'Silke de Vries', address: 'silke@example.org', role: 'parent' }] };
const draft: Draft = { id: 'd1', account: 'a1', thread: 't1', kind: 'reply', to: [wil], cc: [], bcc: [], subject: 'Re: Play date', body: { text: '', html: '' }, attachments: [], savedAt: '', providerSavedAt: '', version: 1, writer: 'u1', savedBy: 'u1' };

async function opened() {
  api.getDraft.mockResolvedValue(draft);
  api.listFrom.mockResolvedValue([]);
  api.listDrafts.mockResolvedValue([]);
  api.listOutbox.mockResolvedValue([]);
  await useComposeStore.getState().open('d1');
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.clearAllMocks();
  localStorage.clear();
  useComposeStore.setState({ draft: null, status: 'idle', save: 'saved', conflict: null, uploads: [], sending: false, sendError: '' });
  useUndoToastStore.setState({ toast: null });
});
afterEach(async () => {
  await useComposeStore.getState().close();
  vi.useRealTimers();
});

describe('saving', () => {
  it('saves 600 ms after the last edit, once, with the version it holds', async () => {
    await opened();
    api.saveDraft.mockResolvedValue({ status: 'saved', draft: { ...draft, version: 2, savedAt: 'now' } });
    useComposeStore.getState().edit({ subject: 'Re: Play date!' });
    useComposeStore.getState().edit({ subject: 'Re: Play date!!' });
    expect(useComposeStore.getState().save).toBe('dirty');
    await vi.advanceTimersByTimeAsync(599);
    expect(api.saveDraft).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(2);
    expect(api.saveDraft).toHaveBeenCalledTimes(1);
    expect(api.saveDraft.mock.calls[0]?.[1]).toMatchObject({ subject: 'Re: Play date!!', version: 1 });
    expect(useComposeStore.getState().save).toBe('saved');
    expect(useComposeStore.getState().draft?.version).toBe(2);
  });

  it('opens the editor again with the body the server rewrote when From changed (the signature follows), but not while the person types', async () => {
    await opened();
    const rewritten = { text: 'Hi -- Home', html: '<p>Hi</p><p>--</p><p>Home</p>' };
    api.saveDraft.mockResolvedValue({ status: 'saved', draft: { ...draft, account: 'a2', version: 2, body: rewritten } });
    const epoch = useComposeStore.getState().bodyEpoch;
    useComposeStore.getState().edit({ account: 'a2' });
    await vi.advanceTimersByTimeAsync(700);
    expect(useComposeStore.getState().draft?.body).toEqual(rewritten);
    expect(useComposeStore.getState().bodyEpoch).toBe(epoch + 1);

    // The same account again: a body the server changed is not adopted (it would move the cursor on every save).
    api.saveDraft.mockResolvedValue({ status: 'saved', draft: { ...draft, account: 'a2', version: 3, body: { text: 'x', html: '<p>x</p>' } } });
    useComposeStore.getState().edit({ subject: 'Again' });
    await vi.advanceTimersByTimeAsync(700);
    expect(useComposeStore.getState().draft?.body).toEqual(rewritten);
    expect(useComposeStore.getState().bodyEpoch).toBe(epoch + 1);
  });

});

describe('sending', () => {
  it('saves first, sends, leaves the toast for ten seconds and Undo gives the draft back', async () => {
    await opened();
    api.saveDraft.mockResolvedValue({ status: 'saved', draft: { ...draft, version: 2 } });
    api.sendDraft.mockResolvedValue({ outbox: 'o1', undoUntil: '', sendAt: null });
    api.undoSend.mockResolvedValue('d1');
    useComposeStore.getState().edit({ to: [home] });
    expect(await useComposeStore.getState().send()).toBe(true);
    expect(api.saveDraft).toHaveBeenCalledTimes(1);
    expect(api.sendDraft).toHaveBeenCalledWith('d1', 2, undefined);
    expect(useUndoToastStore.getState().toast?.text).toBe('Sent to Wil and Silke');
    await vi.advanceTimersByTimeAsync(9000);
    expect(useUndoToastStore.getState().toast).not.toBeNull();
    expect(await useComposeStore.getState().undo()).toBe('d1');
    expect(api.undoSend).toHaveBeenCalledWith('o1');
    expect(useUndoToastStore.getState().toast).toBeNull();
  });

  it('says "Scheduled for Monday 07:30" for Send later and passes the time on', async () => {
    await opened();
    api.sendDraft.mockResolvedValue({ outbox: 'o2', undoUntil: '', sendAt: '2026-11-16T07:30:00+01:00' });
    await useComposeStore.getState().send({ at: '2026-11-16T07:30:00+01:00', words: 'Monday 07:30' });
    expect(api.sendDraft).toHaveBeenCalledWith('d1', 1, '2026-11-16T07:30:00+01:00');
    expect(useUndoToastStore.getState().toast?.text).toBe('Scheduled for Monday 07:30');
  });

  it('keeps the draft and says why when the server refuses', async () => {
    await opened();
    const refusal = new ClientResponseError({ status: 400, response: { message: 'Add someone to send this to.', data: {} } });
    api.sendDraft.mockRejectedValue(refusal);
    expect(await useComposeStore.getState().send()).toBe(false);
    expect(useComposeStore.getState().draft?.id).toBe('d1');
    expect(useComposeStore.getState().sending).toBe(false);
    expect(useUndoToastStore.getState().toast).toBeNull();
    expect(useComposeStore.getState().sendError).toBe('Add someone to send this to.');
  });

  it('says why in Harbour’s words for an account that needs signing in again', async () => {
    await opened();
    api.sendDraft.mockRejectedValue(new ClientResponseError({ status: 503, response: { message: 'Sign in to this account again to send from it.' } }));
    await useComposeStore.getState().send();
    expect(useComposeStore.getState().sendError).toContain('Settings › Mail accounts');
  });

  it('refuses text that is not an address and names it, without asking the server', async () => {
    await opened();
    useComposeStore.getState().edit({ to: [wil, invalidRecipient('silke@x')] });
    expect(await useComposeStore.getState().send()).toBe(false);
    expect(api.sendDraft).not.toHaveBeenCalled();
    expect(useComposeStore.getState().sendError).toBe('“silke@x” is not an e-mail address. Correct it or take it off before sending.');
  });

  it('keeps the toast’s end, so a later screen shows only the time left', async () => {
    await opened();
    api.sendDraft.mockResolvedValue({ outbox: 'o1', undoUntil: '', sendAt: null });
    const before = Date.now();
    await useComposeStore.getState().send();
    const until = useUndoToastStore.getState().toast?.until ?? 0;
    expect(until - before).toBeGreaterThanOrEqual(10_000);
    expect(until - before).toBeLessThan(10_500);
    await vi.advanceTimersByTimeAsync(10_001);
    expect(useUndoToastStore.getState().toast).toBeNull();
  });
});

describe('discarding', () => {
  it('puts the draft away at once and deletes it only when the toast ends', async () => {
    await opened();
    useComposeStore.setState({ drafts: [draft] });
    expect(await useComposeStore.getState().discard()).toBe(true);
    expect(useComposeStore.getState().draft).toBeNull();
    expect(useComposeStore.getState().drafts).toEqual([]);
    expect(useUndoToastStore.getState().toast).toMatchObject({ kind: 'discarded', draft: 'd1', text: 'Draft discarded' });
    expect(api.discardDraft).not.toHaveBeenCalled();
    await vi.advanceTimersByTimeAsync(10_001);
    expect(api.discardDraft).toHaveBeenCalledWith('d1');
  });

  it('gives the draft back on Undo, with the words that were not saved yet', async () => {
    await opened();
    useComposeStore.getState().edit({ subject: 'Unsaved words' });
    await useComposeStore.getState().discard();
    expect(useComposeStore.getState().undoDiscard()).toBe('d1');
    expect(useUndoToastStore.getState().toast).toBeNull();
    await vi.advanceTimersByTimeAsync(11_000);
    expect(api.discardDraft).not.toHaveBeenCalled();
    api.saveDraft.mockResolvedValue({ status: 'saved', draft: { ...draft, subject: 'Unsaved words', version: 2 } });
    await useComposeStore.getState().open('d1');
    expect(useComposeStore.getState().draft?.subject).toBe('Unsaved words');
    await vi.advanceTimersByTimeAsync(700);
    expect(api.saveDraft.mock.calls[0]?.[1]).toMatchObject({ subject: 'Unsaved words', version: 1 });
  });

  it('still discards when the page goes away inside the Undo window (a keepalive request, and the discard is noted for the next page)', async () => {
    await opened();
    await useComposeStore.getState().discard();
    expect(JSON.parse(localStorage.getItem('harbour-mail-discarding') ?? '[]')).toEqual(['d1']);
    api.discardDraft.mockResolvedValue(undefined);
    window.dispatchEvent(new Event('pagehide'));
    expect(api.discardDraft).toHaveBeenCalledWith('d1', true);
    // The page never got to hear back: the note stays until a later page has finished it.
    expect(localStorage.getItem('harbour-mail-discarding')).not.toBeNull();
  });

  it('finishes a discard an earlier page left, on the next load, and keeps it out of the list', async () => {
    localStorage.setItem('harbour-mail-discarding', JSON.stringify(['d1', 'gone']));
    api.discardDraft.mockImplementation((id: string) => (id === 'gone' ? Promise.reject(new ClientResponseError({ status: 404, response: {} })) : Promise.resolve()));
    api.listDrafts.mockResolvedValue([draft, { ...draft, id: 'd2' }]);
    api.listOutbox.mockResolvedValue([]);
    vi.resetModules();
    const fresh = await import('./composeStore');
    await fresh.useComposeStore.getState().loadLists();
    expect(api.discardDraft).toHaveBeenCalledWith('d1');
    expect(api.discardDraft).toHaveBeenCalledWith('gone');
    expect(localStorage.getItem('harbour-mail-discarding')).toBeNull();
    expect(fresh.useComposeStore.getState().drafts.map((d) => d.id)).toEqual(['d1', 'd2']);
  });

  it('discards an empty new mail at once and quietly', async () => {
    await opened();
    await useComposeStore.getState().discard({ quiet: true });
    expect(api.discardDraft).toHaveBeenCalledWith('d1');
    expect(useUndoToastStore.getState().toast).toBeNull();
  });
});

describe('an untouched draft', () => {
  it('is deleted when the person leaves without editing, and kept once something was typed', async () => {
    api.discardDraft.mockResolvedValue(undefined);
    api.getDraft.mockResolvedValue({ ...draft, untouched: true });
    api.listFrom.mockResolvedValue([]);
    api.listDrafts.mockResolvedValue([]);
    api.listOutbox.mockResolvedValue([]);
    await useComposeStore.getState().open('d1');
    await useComposeStore.getState().close();
    await vi.advanceTimersByTimeAsync(10);
    expect(api.discardDraft).toHaveBeenCalledWith('d1');

    api.discardDraft.mockClear();
    await useComposeStore.getState().open('d1');
    api.saveDraft.mockResolvedValue({ status: 'saved', draft: { ...draft, version: 2, untouched: false, subject: 'Re: x' } });
    useComposeStore.getState().edit({ subject: 'Re: x' });
    await useComposeStore.getState().close();
    expect(api.discardDraft).not.toHaveBeenCalled();
  });
});

describe('attaching', () => {
  it('attaches several files one after the other, showing each one’s progress', async () => {
    await opened();
    let finish: (v: unknown) => void = () => undefined;
    api.attachFile.mockImplementation((_d: string, file: File, progress: (n: number) => void) => {
      progress(file.size / 2);
      return new Promise((resolve) => {
        finish = resolve;
      });
    });
    const a = new File(['a'.repeat(10)], 'a.pdf');
    const b = new File(['b'.repeat(20)], 'b.pdf');
    const done = useComposeStore.getState().attach([a, b]);
    await vi.advanceTimersByTimeAsync(0);
    expect(useComposeStore.getState().uploads).toMatchObject([{ name: 'a.pdf', size: 10, sent: 5 }]);
    finish({ attachment: { id: 'x1', name: 'a.pdf', type: 'application/pdf', size: 10 }, version: 0 });
    await vi.advanceTimersByTimeAsync(0);
    expect(useComposeStore.getState().uploads).toMatchObject([{ name: 'b.pdf', sent: 10 }]);
    finish({ attachment: { id: 'x2', name: 'b.pdf', type: 'application/pdf', size: 20 }, version: 0 });
    await done;
    expect(useComposeStore.getState().uploads).toEqual([]);
    expect(useComposeStore.getState().draft?.attachments.map((x) => x.id)).toEqual(['x1', 'x2']);
  });

  it('takes the version an attachment leaves, so the next save is not stale (no 409), and no save runs during the upload', async () => {
    await opened();
    let finish: (v: unknown) => void = () => undefined;
    api.attachFile.mockImplementation(() => new Promise((resolve) => (finish = resolve)));
    api.saveDraft.mockResolvedValue({ status: 'saved', draft: { ...draft, version: 3 } });
    const done = useComposeStore.getState().attach([new File(['x'], 'p.pdf')]);
    await vi.waitFor(() => expect(api.attachFile).toHaveBeenCalled());
    useComposeStore.getState().edit({ subject: 'Typed during the upload' });
    await vi.advanceTimersByTimeAsync(2000);
    expect(api.saveDraft).not.toHaveBeenCalled();
    finish({ attachment: { id: 'p1', name: 'p.pdf', type: 'application/pdf', size: 1 }, version: 2 });
    await done;
    await vi.advanceTimersByTimeAsync(2000);
    expect(api.saveDraft.mock.calls[0]?.[1]).toMatchObject({ subject: 'Typed during the upload', version: 2 });
    expect(useComposeStore.getState().save).toBe('saved');
  });

  it('names the file that was too big', async () => {
    await opened();
    api.attachFile.mockRejectedValue(new ClientResponseError({ status: 413, response: {} }));
    await useComposeStore.getState().attach([new File(['x'], 'film.mov')]);
    expect(toasts.toastError).toHaveBeenCalledWith('“film.mov” was not attached: attachments can be 25 MB in all.');
  });
});

describe('starting', () => {
  it('says what could not be started, in Harbour’s words', async () => {
    api.createDraft.mockRejectedValue(new ClientResponseError({ status: 500, response: { message: 'A reply could not be started.' } }));
    expect(await useComposeStore.getState().start({ kind: 'new' })).toBeNull();
    expect(toasts.toastError).toHaveBeenCalledWith('A new mail could not be started. Try again.');
    expect(startFailedText('forward', 502)).toContain('the forward could not be started');
    expect(startFailedText('reply', 503)).toBe('That account needs its password again before it can send.');
  });

  it('starts a new mail with the people from Contacts in To', async () => {
    const fresh = { ...draft, id: 'd9', kind: 'new' as const, to: [], subject: '', version: 1 };
    api.createDraft.mockResolvedValue(fresh);
    api.saveDraft.mockResolvedValue({ status: 'saved', draft: { ...fresh, to: [home], version: 2 } });
    expect(await useComposeStore.getState().start({ kind: 'new' }, [home])).toBe('d9');
    expect(api.saveDraft).toHaveBeenCalledWith('d9', expect.objectContaining({ to: [home], version: 1 }));
  });

  it('opens a draft it has just started without asking the server for it again', async () => {
    const made = { ...draft, id: 'd8', kind: 'new' as const, to: [], subject: '' };
    api.createDraft.mockResolvedValue(made);
    api.listFrom.mockResolvedValue([]);
    api.listDrafts.mockResolvedValue([]);
    api.listOutbox.mockResolvedValue([]);
    api.getDraft.mockClear();
    expect(await useComposeStore.getState().start({ kind: 'new' })).toBe('d8');
    await useComposeStore.getState().open('d8');
    expect(api.getDraft).not.toHaveBeenCalled();
    expect(api.listFrom).toHaveBeenCalledTimes(1);
    expect(useComposeStore.getState().draft?.id).toBe('d8');
    // Used once: opening it again asks the server.
    api.getDraft.mockResolvedValue(made);
    await useComposeStore.getState().open('d8');
    expect(api.getDraft).toHaveBeenCalledTimes(1);
  });

  it('keeps the started mail when its recipients could not be filled in, and says so', async () => {
    api.createDraft.mockResolvedValue({ ...draft, id: 'd9', to: [] });
    api.saveDraft.mockRejectedValue(new Error('offline'));
    expect(await useComposeStore.getState().start({ kind: 'new' }, [wil])).toBe('d9');
    expect(toasts.toastError).toHaveBeenCalledWith('The mail is started, but who it goes to could not be filled in.');
  });

  it('keeps the started reply when the chosen quick reply could not be put in, and says that', async () => {
    api.createDraft.mockResolvedValue({ ...draft, id: 'd9', kind: 'reply' });
    api.saveDraft.mockRejectedValue(new Error('offline'));
    expect(await useComposeStore.getState().start({ kind: 'reply', replyTo: 'm1' }, [], 'Yes, I can drive')).toBe('d9');
    expect(toasts.toastError).toHaveBeenCalledWith('The reply is started, but the chosen reply could not be put in. Type it in.');
  });

  it('asks before starting another mail while the open draft’s text cannot be saved', async () => {
    await opened();
    api.saveDraft.mockRejectedValue(new Error('offline'));
    useComposeStore.getState().edit({ subject: 'Unsaved words' });
    api.createDraft.mockResolvedValue({ ...draft, id: 'd9', kind: 'new', to: [] });

    const kept = useComposeStore.getState().start({ kind: 'new' });
    await vi.waitFor(() => expect(useConfirmStore.getState().isOpen).toBe(true));
    expect(useConfirmStore.getState().title).toBe('Start another mail without saving?');
    useConfirmStore.getState().cancel();
    expect(await kept).toBeNull();
    expect(api.createDraft).not.toHaveBeenCalled();

    const lost = useComposeStore.getState().start({ kind: 'new' });
    await vi.waitFor(() => expect(useConfirmStore.getState().isOpen).toBe(true));
    useConfirmStore.getState().confirm();
    expect(await lost).toBe('d9');
  });

  it('puts a quick reply at the top of a reply in progress, once it is open, and opens the editor on it again', async () => {
    const epoch = useComposeStore.getState().bodyEpoch;
    const adding = useComposeStore.getState().addLead('d1', 'Yes, I can drive');
    await opened();
    expect(await adding).toBe(true);
    const body = useComposeStore.getState().draft?.body;
    expect(body?.text.startsWith('Yes, I can drive\n')).toBe(true);
    expect(body?.html.startsWith('<p>Yes, I can drive</p>')).toBe(true);
    expect(useComposeStore.getState().bodyEpoch).toBe(epoch + 1);
  });

  it('adds people to To of the open draft, once it is open', async () => {
    const adding = useComposeStore.getState().addRecipients('d1', [home, wil]);
    await opened();
    await adding;
    expect(useComposeStore.getState().draft?.to).toEqual([wil, home]);
  });
});
