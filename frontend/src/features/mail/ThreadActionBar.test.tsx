/**
 * @file ThreadActionBar.test.tsx
 * @description The phone's bar for an open thread: Snooze sits between Archive and Move for a thread in the Inbox or one that waits, and is left out of a thread elsewhere; Reply answers the sender, also in a conversation (Reply all is in More).
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { ThreadRow } from '@/api/mailTypes';
import { ThreadActionBar } from './ThreadActionBar';

const start = vi.hoisted(() => vi.fn());
vi.mock('./replyStart', () => ({ useStartDraft: () => start }));
vi.mock('./useThreadMenu', () => ({ useThreadMenu: () => ({ open: vi.fn(), menu: null, isOpen: false, triggerProps: {} }) }));
vi.mock('./SnoozeMenu', () => ({ SnoozeDialog: () => null }));
vi.mock('./snoozeAt', () => ({ snoozeUntil: vi.fn() }));
vi.mock('@/stores/mailStore', () => ({ useMailStore: { getState: () => ({ archive: vi.fn(), move: vi.fn(), moveChip: vi.fn(), setFlags: vi.fn() }) } }));
vi.mock('@/stores/mailAccountsStore', () => ({ useMailAccountsStore: Object.assign((select: (s: { folders: Record<string, never> }) => unknown) => select({ folders: {} }), { getState: () => ({ loadFolders: vi.fn() }) }) }));
vi.mock('@/stores/householdStore', () => ({ useHouseholdStore: (select: (s: { household: null }) => unknown) => select({ household: null }) }));
vi.mock('@frameer/components', () => ({ useContextMenu: () => ({ open: vi.fn(), menu: null, isOpen: false, triggerProps: {} }) }));
vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => <span /> }));

const thread = (over: Partial<ThreadRow> = {}): ThreadRow => ({ id: 't1', account: 'a1', count: 1, inbox: true, flagged: false, unread: false, snoozedUntil: '', ...over }) as ThreadRow;
const names = () => screen.getAllByRole('button').map((b) => b.textContent);

describe('ThreadActionBar', () => {
  it('puts Snooze between Archive and Move for an Inbox thread', () => {
    render(<ThreadActionBar thread={thread()} href="/mail/threads/t1" />);
    expect(names()).toEqual(['Archive', 'Snooze', 'Move', 'Star', 'Reply', 'More']);
    expect(screen.getByRole('button', { name: 'Snooze' })).toHaveAttribute('aria-pressed', 'false');
  });

  it('shows a waiting thread as snoozed, and leaves Snooze out of a thread elsewhere', () => {
    const { rerender } = render(<ThreadActionBar thread={thread({ inbox: false, snoozedUntil: '2026-11-09T07:30:00Z' })} href="/x" />);
    expect(screen.getByRole('button', { name: 'Snooze' })).toHaveAttribute('aria-pressed', 'true');
    rerender(<ThreadActionBar thread={thread({ inbox: false })} href="/x" />);
    expect(screen.queryByRole('button', { name: 'Snooze' })).toBeNull();
  });

  it('answers the sender with Reply, also in a conversation of several messages', () => {
    render(<ThreadActionBar thread={thread({ count: 4 })} href="/x" />);
    fireEvent.click(screen.getByRole('button', { name: 'Reply' }));
    expect(start).toHaveBeenLastCalledWith('reply');
  });
});
