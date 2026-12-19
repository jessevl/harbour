/**
 * @file MailBar.test.tsx
 * @description The open thread's bar: everything but Reply is an icon with a name, the star and Unread show the thread's state, Move to Home mailbox is there only where the move is allowed and moves the thread, and Reply's side menu chooses between Reply and Reply all, with the menu button's keys and focus; More has Mute and Block sender (asked first, not in Sent).
 */
import { act, fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ThreadRow } from '@/api/mailTypes';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { ThreadButtons } from './MailBar';

const start = vi.hoisted(() => vi.fn(() => Promise.resolve(true)));
const store = vi.hoisted(() => ({ setFlags: vi.fn(), moveHome: vi.fn(), setMuted: vi.fn(), archive: vi.fn(), move: vi.fn(), block: vi.fn() }));
const canHome = vi.hoisted(() => ({ value: true }));
vi.mock('@/lib/useCanMoveHome', () => ({ useCanMoveHome: () => canHome.value }));
vi.mock('./replyStart', () => ({ useStartDraft: () => start }));
vi.mock('./MoveMenu', () => ({ MoveMenu: () => <button type="button" aria-label="Move" /> }));
vi.mock('@/stores/mailStore', () => ({ useMailStore: Object.assign(<T,>(select: (state: { detail: null }) => T) => select({ detail: null }), { getState: () => store }) }));
vi.mock('@frameer/components', () => ({ ChromeIcon: () => <span /> }));
vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => <span /> }));

function thread(over: Partial<ThreadRow> = {}): ThreadRow {
  return { id: 't1', count: 3, inbox: true, flagged: false, unread: false, muted: false, participants: [], ...over } as ThreadRow;
}

describe('ThreadButtons', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    canHome.value = true;
  });

  it('shows Reply in words and the rest as named icons', () => {
    render(<ThreadButtons thread={thread()} />);
    expect(screen.getByRole('button', { name: 'Reply' })).toHaveTextContent('Reply');
    for (const name of ['Forward', 'Archive', 'Star', 'Unread', 'Move to Home mailbox', 'More']) expect(screen.getByRole('button', { name })).toHaveTextContent('');
  });

  it('shows the state of the star and Unread', () => {
    const { rerender } = render(<ThreadButtons thread={thread()} />);
    for (const name of ['Star', 'Unread']) expect(screen.getByRole('button', { name })).toHaveAttribute('aria-pressed', 'false');
    rerender(<ThreadButtons thread={thread({ flagged: true, unread: true })} />);
    for (const name of ['Star', 'Unread']) expect(screen.getByRole('button', { name })).toHaveAttribute('aria-pressed', 'true');
    fireEvent.click(screen.getByRole('button', { name: 'Star' }));
    expect(store.setFlags).toHaveBeenCalledWith('t1', { flagged: false });
    fireEvent.click(screen.getByRole('button', { name: 'Unread' }));
    expect(store.setFlags).toHaveBeenCalledWith('t1', { seen: true });
  });

  it('moves the thread to the Home mailbox, and has no button where the move is not allowed', () => {
    const { rerender } = render(<ThreadButtons thread={thread()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Move to Home mailbox' }));
    expect(store.moveHome).toHaveBeenCalledWith('t1');
    canHome.value = false;
    rerender(<ThreadButtons thread={thread()} />);
    expect(screen.queryByRole('button', { name: 'Move to Home mailbox' })).toBeNull();
  });

  it('replies to the sender, and offers Reply all on the side', () => {
    render(<ThreadButtons thread={thread()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Reply' }));
    expect(start).toHaveBeenLastCalledWith('reply');
    const options = screen.getByRole('button', { name: 'Reply options' });
    fireEvent.click(options);
    expect(options).toHaveAttribute('aria-expanded', 'true');
    fireEvent.click(screen.getByRole('menuitem', { name: 'Reply all' }));
    expect(start).toHaveBeenLastCalledWith('reply-all');
    expect(screen.queryByRole('menu')).toBeNull();
    fireEvent.click(options);
    fireEvent.keyDown(document, { key: 'Escape' });
    expect(screen.queryByRole('menu')).toBeNull();
  });
});

describe('More menu', () => {
  it('opens a menu with Mute outside the bar (which clips its overflow) and mutes the thread', () => {
    const { container } = render(<div style={{ overflow: 'hidden' }}><ThreadButtons thread={thread()} /></div>);
    const more = screen.getByRole('button', { name: 'More' });
    fireEvent.click(more);
    expect(more).toHaveAttribute('aria-expanded', 'true');
    const menu = screen.getByRole('menu');
    expect(container.contains(menu)).toBe(false);
    fireEvent.click(screen.getByRole('menuitem', { name: 'Mute this thread' }));
    expect(store.setMuted).toHaveBeenCalledWith('t1', true);
    expect(screen.queryByRole('menu')).toBeNull();
  });

  it('offers Block for the newest sender, asks first and then blocks; not in Sent', () => {
    const zoe = { name: 'Zoe Zee', address: 'zoe@x.test', me: false, card: '', hue: null };
    const { unmount } = render(<ThreadButtons thread={thread({ participants: [zoe] })} />);
    fireEvent.click(screen.getByRole('button', { name: 'More' }));
    fireEvent.click(screen.getByRole('menuitem', { name: 'Block Zoe Zee…' }));
    expect(useConfirmStore.getState().title).toBe('Block Zoe Zee?');
    expect(store.block).not.toHaveBeenCalled();
    useConfirmStore.getState().confirm();
    expect(store.block).toHaveBeenCalledWith('t1', { address: 'zoe@x.test', name: 'Zoe Zee' });
    unmount();
    render(<ThreadButtons thread={thread({ participants: [zoe] })} place="sent" />);
    fireEvent.click(screen.getByRole('button', { name: 'More' }));
    expect(screen.queryByRole('menuitem', { name: /Block/ })).toBeNull();
  });

  it('offers Unmute for a muted thread', () => {
    render(<ThreadButtons thread={thread({ muted: true })} />);
    fireEvent.click(screen.getByRole('button', { name: 'More' }));
    fireEvent.click(screen.getByRole('menuitem', { name: 'Unmute this thread' }));
    expect(store.setMuted).toHaveBeenCalledWith('t1', false);
  });
});

describe('Archive in the bar', () => {
  it('archives through the store, which tells the page to move on', () => {
    render(<ThreadButtons thread={thread()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Archive' }));
    expect(store.archive).toHaveBeenCalledWith('t1');
  });

  it('puts the focus in a menu as it opens, moves it with the arrows and gives it back on Escape and after a choice', () => {
    render(<ThreadButtons thread={thread()} />);
    const options = screen.getByRole('button', { name: 'Reply options' });
    act(() => options.focus());
    fireEvent.click(options);
    expect(screen.getByRole('menuitem', { name: 'Reply' })).toHaveFocus();
    fireEvent.keyDown(screen.getByRole('menuitem', { name: 'Reply' }), { key: 'ArrowDown' });
    expect(screen.getByRole('menuitem', { name: 'Reply all' })).toHaveFocus();
    fireEvent.keyDown(screen.getByRole('menuitem', { name: 'Reply all' }), { key: 'Escape' });
    expect(screen.queryByRole('menu')).toBeNull();
    expect(options).toHaveFocus();
    fireEvent.keyDown(options, { key: 'ArrowDown' });
    fireEvent.click(screen.getByRole('menuitem', { name: 'Reply all' }));
    expect(start).toHaveBeenCalledWith('reply-all');
    expect(options).toHaveFocus();
  });
});

