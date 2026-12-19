/**
 * @file replyStart.test.tsx
 * @description A reply from a row's menu goes to the thread first and answers it only once it is open there (inline on a desktop), never while another thread shows; one that cannot be opened makes no draft. A reply on the compose page remembers the thread it came from, so Send and Discard go back there; a new mail goes back to the Inbox. A quick reply tapped while a reply is in progress goes into that draft.
 */
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { MessageRow, ThreadDetail, ThreadRow } from '@/api/mailTypes';
import { useMailStore } from '@/stores/mailStore';
import { replyFromRow, returnPath, startDraft, threadOpened } from './replyStart';

const compose = vi.hoisted(() => ({ start: vi.fn(), addLead: vi.fn(), drafts: [] as unknown[], draftsLoaded: true, loadLists: vi.fn() }));
const toasts = vi.hoisted(() => ({ toastError: vi.fn() }));
vi.mock('@frameer/components', () => toasts);
const inline = vi.hoisted(() => ({ openInline: vi.fn() }));
vi.mock('@/stores/composeStore', () => ({ useComposeStore: { getState: () => compose } }));
vi.mock('@/stores/composeWindowStore', () => ({ useComposeWindowStore: { getState: () => inline } }));
vi.mock('@/api/mailApi', () => ({ subscribeMail: vi.fn(() => () => undefined) }));

const message = (id: string): MessageRow => ({ id, messageId: `<${id}@x>`, from: { name: 'Koos', address: 'koos@x.nl', me: false, card: '', hue: null }, to: [], cc: [], date: '2026-11-09T08:00:00+01:00', snippet: '', seen: true, flagged: false, answered: false, folder: 'inbox', attachments: [], findings: [] });
const detail = (thread: string): ThreadDetail => ({ thread: { id: thread } as ThreadRow, messages: [message(`${thread}-m`)], findings: [], events: [] });

beforeEach(() => {
  vi.clearAllMocks();
  compose.start.mockResolvedValue('d1');
  compose.drafts = [];
  useMailStore.setState({ detail: detail('other'), detailId: 'other', detailFailed: false });
  window.history.replaceState(null, '', '/mail/inbox/other');
});

describe('replyFromRow', () => {
  it('goes to the thread and answers it once it is open there, inline on a desktop', async () => {
    const navigate = vi.fn(async ({ to }: { to: string }) => {
      window.history.replaceState(null, '', to);
      useMailStore.setState({ detailId: 't1', detail: null });
    });
    const done = replyFromRow(navigate as never, false, 't1', '/mail/inbox/t1', 'reply-all');
    await vi.waitFor(() => expect(navigate).toHaveBeenCalledWith({ to: '/mail/inbox/t1' }));
    expect(compose.start).not.toHaveBeenCalled();
    useMailStore.setState({ detail: detail('t1') });
    expect(await done).toBe(true);
    expect(compose.start).toHaveBeenCalledWith({ kind: 'reply-all', replyTo: 't1-m' });
    expect(inline.openInline).toHaveBeenCalledWith({ thread: 't1', draft: 'd1' });
  });

  it('makes no draft when the thread cannot be opened', async () => {
    const navigate = vi.fn(async () => {
      useMailStore.setState({ detailId: 't2', detail: null, detailFailed: true });
    });
    expect(await replyFromRow(navigate as never, false, 't2', '/mail/inbox/t2', 'reply')).toBe(false);
    expect(compose.start).not.toHaveBeenCalled();
  });

  it('answers at once when the thread is already open', async () => {
    window.history.replaceState(null, '', '/mail/inbox/other');
    const navigate = vi.fn();
    expect(await replyFromRow(navigate as never, false, 'other', '/mail/inbox/other', 'forward')).toBe(true);
    expect(navigate).not.toHaveBeenCalled();
    expect(compose.start).toHaveBeenCalledWith({ kind: 'forward', forward: 'other-m' });
  });
});

describe('Reply again', () => {
  it('resumes the reply draft in progress for the thread instead of making another', async () => {
    compose.drafts = [{ id: 'd9', thread: 'other', kind: 'reply', savedAt: '2026-11-09T08:00:00Z' }];
    expect(await startDraft(vi.fn() as never, false, 'reply-all')).toBe(true);
    expect(compose.start).not.toHaveBeenCalled();
    expect(inline.openInline).toHaveBeenCalledWith({ thread: 'other', draft: 'd9' });
  });

  it('puts a quick reply at the top of the reply in progress instead of dropping it, and says so when it cannot', async () => {
    compose.drafts = [{ id: 'd9', thread: 'other', kind: 'reply', savedAt: '2026-11-09T08:00:00Z' }];
    compose.addLead.mockResolvedValue(true);
    expect(await startDraft(vi.fn() as never, false, 'reply', null, 'Yes, I can drive')).toBe(true);
    expect(compose.start).not.toHaveBeenCalled();
    expect(compose.addLead).toHaveBeenCalledWith('d9', 'Yes, I can drive');
    expect(toasts.toastError).not.toHaveBeenCalled();

    compose.addLead.mockResolvedValue(false);
    await startDraft(vi.fn() as never, false, 'reply', null, 'Yes, I can drive');
    expect(toasts.toastError).toHaveBeenCalledWith('Your reply in progress is open, but the chosen reply could not be put in. Type it in.');
  });

  it('makes a forward of its own even when a reply is in progress', async () => {
    compose.drafts = [{ id: 'd9', thread: 'other', kind: 'reply', savedAt: '2026-11-09T08:00:00Z' }];
    await startDraft(vi.fn() as never, false, 'forward');
    expect(compose.start).toHaveBeenCalledWith({ kind: 'forward', forward: 'other-m' });
  });
});

describe('threadOpened', () => {
  it('gives up after its time', async () => {
    vi.useFakeTimers();
    const opened = threadOpened('never', 1000);
    vi.advanceTimersByTime(1001);
    expect(await opened).toBe(false);
    vi.useRealTimers();
  });
});

describe('returnPath', () => {
  it('goes back to where a reply on the compose page was started', async () => {
    window.history.replaceState(null, '', '/mail/folders/f9/other');
    const navigate = vi.fn();
    await startDraft(navigate as never, true, 'reply');
    expect(navigate).toHaveBeenCalledWith({ to: '/mail/compose/$draftId', params: { draftId: 'd1' } });
    expect(returnPath({ id: 'd1', kind: 'reply', thread: 'other' })).toBe('/mail/folders/f9/other');
  });

  it('falls back to the thread under the Inbox, and sends a new mail to the Inbox', () => {
    expect(returnPath({ id: 'unknown', kind: 'reply', thread: 't7' })).toBe('/mail/inbox/t7');
    expect(returnPath({ id: 'unknown', kind: 'new', thread: '' })).toBe('/mail/inbox');
  });
});
