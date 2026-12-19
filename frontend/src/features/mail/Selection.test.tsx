/**
 * @file Selection.test.tsx
 * @description Selecting several threads on screen: a row's checkbox selects it and a Shift-click extends from the last one, the floating pill counts them and offers everything else as named icons that show the selection's state, leaves out what cannot work in Sent and Trash, opens its Move menu above itself, offers Wake now when every selected thread waits, and sends each choice as one bulk change.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { ThreadRow } from '@/api/mailTypes';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useMailSelectionStore } from '@/stores/mailSelectionStore';
import { MailSelectionPill } from './MailSelectionPill';
import { ThreadRow as Row } from './ThreadRow';

const bulk = vi.hoisted(() => ({ applyBulk: vi.fn(() => Promise.resolve([])) }));
vi.mock('@/stores/mailBulk', async () => ({ ...(await vi.importActual<object>('@/stores/mailBulk')), ...bulk }));
vi.mock('@/stores/mailStore', () => ({ useMailStore: { getState: () => ({}) } }));
vi.mock('@frameer/components', async () => ({
  ChromeIcon: () => <span />,
  SelectionPill: (await import('@frameer/components/ui/SelectionPill')).SelectionPill,
  toastSuccess: vi.fn(),
  toastError: vi.fn(),
  useContextMenu: () => ({ triggerProps: {}, open: () => false, close: () => undefined, isOpen: false, menu: null }),
}));
vi.mock('@frameer/icons/LineIcon', () => ({ LineIcon: () => <span /> }));
vi.mock('./replyStart', () => ({ useStartDraft: () => vi.fn() }));
vi.mock('./SnoozeMenu', () => ({ SnoozeMenu: (p: { snoozed: boolean; onWake?: () => void }) => <button type="button" aria-label="Snooze" aria-pressed={p.snoozed} onClick={p.onWake} />, SnoozeDialog: () => null }));
vi.mock('@/api/mailApi', () => ({ listFolders: vi.fn(() => Promise.resolve([])), listAccounts: vi.fn(), subscribeMail: vi.fn(() => () => undefined) }));

const row = (id: string, over: Partial<ThreadRow> = {}): ThreadRow => ({ id, account: 'a', subject: `Subject ${id}`, who: id, participants: [], count: 1, unread: false, flagged: false, inbox: true, snoozedUntil: '', chip: '', folders: [], lastDate: '2026-11-09T08:00:00+01:00', snippet: '', ...over }) as ThreadRow;
const ORDER = ['t1', 't2', 't3', 't4'];

beforeEach(() => {
  vi.clearAllMocks();
  useMailSelectionStore.setState({ ids: [], anchor: null, selecting: false });
});

describe('a row', () => {
  const list = (id: string) => <Row key={id} row={row(id)} href={`/mail/inbox/${id}`} current={false} today="2026-11-09" order={{ current: ORDER }} selectable phone={false} />;

  it('is selected by its checkbox, and a Shift-click extends from the last one', () => {
    render(<ul>{ORDER.map(list)}</ul>);
    fireEvent.click(screen.getByRole('checkbox', { name: 'Select Subject t1' }));
    expect(useMailSelectionStore.getState().ids).toEqual(['t1']);
    expect(screen.getByRole('checkbox', { name: 'Select Subject t1' })).toBeChecked();
    expect(screen.getAllByTestId('thread-row')[0]).toHaveAttribute('data-selected', 'true');
    fireEvent.click(screen.getByRole('checkbox', { name: 'Select Subject t3' }), { shiftKey: true });
    expect(useMailSelectionStore.getState().ids).toEqual(['t1', 't2', 't3']);
    fireEvent.click(screen.getByRole('checkbox', { name: 'Select Subject t2' }));
    expect(useMailSelectionStore.getState().ids).toEqual(['t1', 't3']);
  });

  it('is selected by a Ctrl-click or a Shift-click on the row instead of opening it', () => {
    render(<ul>{ORDER.map(list)}</ul>);
    const links = screen.getAllByRole('link');
    expect(fireEvent.click(links[1] as HTMLElement, { ctrlKey: true })).toBe(false);
    expect(useMailSelectionStore.getState().ids).toEqual(['t2']);
    fireEvent.click(links[3] as HTMLElement, { shiftKey: true });
    expect(useMailSelectionStore.getState().ids).toEqual(['t2', 't3', 't4']);
  });

  it('has no checkbox where selecting is not offered', () => {
    render(
      <ul>
        <Row row={row('t1')} href="/mail/inbox/t1" current={false} today="2026-11-09" order={{ current: [] }} selectable={false} phone={false} />
      </ul>,
    );
    expect(screen.queryByRole('checkbox')).toBeNull();
  });
});

describe('MailSelectionPill', () => {
  const bar = (rows: ThreadRow[], place: Parameters<typeof MailSelectionPill>[0]['place'] = 'inbox') => render(<MailSelectionPill rows={rows} place={place} />);

  it('says how many in words and offers the rest as named icons', () => {
    bar([row('t1'), row('t2'), row('t3')]);
    expect(screen.getByRole('status', { name: '3 selected' })).toHaveTextContent('3');
    expect(screen.getByRole('toolbar', { name: 'Selected conversations' })).toBeInTheDocument();
    for (const name of ['Archive', 'Snooze', 'Move', 'Star', 'Unread', 'Trash', 'Clear selection']) expect(screen.getByRole('button', { name })).toHaveTextContent('');
    expect(screen.getByRole('button', { name: 'Archive' })).toHaveAttribute('title');
  });

  it('shows the selection state in the star and Unread, and sends the change', () => {
    const { unmount } = bar([row('t1'), row('t2')]);
    expect(screen.getByRole('button', { name: 'Star' })).toHaveAttribute('aria-pressed', 'false');
    fireEvent.click(screen.getByRole('button', { name: 'Star' }));
    expect(bulk.applyBulk).toHaveBeenLastCalledWith(['t1', 't2'], { action: 'flags', flagged: true }, expect.anything());
    fireEvent.click(screen.getByRole('button', { name: 'Unread' }));
    expect(bulk.applyBulk).toHaveBeenLastCalledWith(['t1', 't2'], { action: 'flags', seen: false }, expect.anything());
    unmount();
    bar([row('t1', { flagged: true, unread: true }), row('t2', { flagged: true, unread: true })]);
    expect(screen.getByRole('button', { name: 'Star' })).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByRole('button', { name: 'Unread' })).toHaveAttribute('aria-pressed', 'true');
    fireEvent.click(screen.getByRole('button', { name: 'Star' }));
    expect(bulk.applyBulk).toHaveBeenLastCalledWith(['t1', 't2'], { action: 'flags', flagged: false }, expect.anything());
    fireEvent.click(screen.getByRole('button', { name: 'Unread' }));
    expect(bulk.applyBulk).toHaveBeenLastCalledWith(['t1', 't2'], { action: 'flags', seen: true }, expect.anything());
  });

  it('archives and trashes', () => {
    render(<MailSelectionPill rows={[row('t1'), row('t2')]} place="inbox" />);
    fireEvent.click(screen.getByRole('button', { name: 'Archive' }));
    expect(bulk.applyBulk).toHaveBeenLastCalledWith(['t1', 't2'], { action: 'archive' }, expect.anything());
    fireEvent.click(screen.getByRole('button', { name: 'Trash' }));
    expect(bulk.applyBulk).toHaveBeenLastCalledWith(['t1', 't2'], { action: 'trash' }, expect.anything());
  });

  it('leaves out Archive, Snooze and Move in Sent, and Trash in Trash', () => {
    const { unmount } = bar([row('t1', { inbox: false })], 'sent');
    for (const name of ['Archive', 'Snooze', 'Move', 'Back to Inbox']) expect(screen.queryByRole('button', { name })).toBeNull();
    for (const name of ['Star', 'Unread', 'Trash']) expect(screen.getByRole('button', { name })).toBeInTheDocument();
    unmount();
    bar([row('t1', { inbox: false })], 'trash');
    expect(screen.queryByRole('button', { name: 'Trash' })).toBeNull();
    expect(screen.queryByRole('button', { name: 'Archive' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Back to Inbox' }));
    expect(bulk.applyBulk).toHaveBeenLastCalledWith(['t1'], { action: 'move', to: 'inbox' }, expect.anything());
  });

  it('offers Move to Home mailbox only when there is a Home mailbox and a thread may go', () => {
    useMailAccountsStore.setState({ accounts: [] });
    const { unmount } = render(<MailSelectionPill rows={[row('t1')]} place="inbox" />);
    expect(screen.queryByRole('button', { name: 'Move to Home mailbox' })).toBeNull();
    unmount();
    useMailAccountsStore.setState({ accounts: [{ id: 'h', address: 'home@harbour.test', name: 'Home', owner: '', home: true, protocol: 'imap', auth: 'password', imap: null, smtp: null, state: 'ok', error: '', lastSyncAt: '', progress: null, lan: false, signature: '', signatureHtml: '', aliases: [] }] });
    render(<MailSelectionPill rows={[row('t1'), row('t2', { home: true })]} place="inbox" />);
    fireEvent.click(screen.getByRole('button', { name: 'Move to Home mailbox' }));
    expect(bulk.applyBulk).toHaveBeenLastCalledWith(['t1', 't2'], { action: 'home' }, expect.anything());
  });

  it('opens Move above the pill, no taller than the room there, with a working class', () => {
    bar([row('t1'), row('t2')]);
    const move = screen.getByRole('button', { name: 'Move' });
    // The menu is placed from the box around its button.
    const box = move.parentElement ?? move;
    box.getBoundingClientRect = () => ({ top: 700, bottom: 736, right: 600, left: 560, width: 40, height: 36, x: 560, y: 700, toJSON: () => ({}) });
    fireEvent.click(move);
    const menu = screen.getByRole('menu');
    expect(menu.style.bottom).toBe(`${window.innerHeight - 700 + 4}px`);
    expect(menu.style.top).toBe('');
    expect(menu.style.maxHeight).toBe('688px');
    expect(menu.className.split(' ')).toEqual(expect.arrayContaining(['z-50', 'min-w-[180px]', 'overflow-y-auto']));
  });

  it('offers Wake now when every selected thread waits, and wakes them in one change', () => {
    const { unmount } = bar([row('t1'), row('t2', { snoozedUntil: '2026-11-10T07:30:00+01:00' })]);
    expect(screen.getByRole('button', { name: 'Snooze' })).toHaveAttribute('aria-pressed', 'false');
    unmount();
    bar([row('t1', { inbox: false, snoozedUntil: '2026-11-10T07:30:00+01:00' }), row('t2', { inbox: false, snoozedUntil: '2026-11-11T07:30:00+01:00' })], 'snoozed');
    const snooze = screen.getByRole('button', { name: 'Snooze' });
    expect(snooze).toHaveAttribute('aria-pressed', 'true');
    fireEvent.click(snooze);
    expect(bulk.applyBulk).toHaveBeenLastCalledWith(['t1', 't2'], { action: 'snooze', until: null }, expect.anything());
  });

  it('clears the selection', () => {
    useMailSelectionStore.setState({ ids: ['t1'], anchor: 't1', selecting: false });
    bar([row('t1')]);
    fireEvent.click(screen.getByRole('button', { name: 'Clear selection' }));
    expect(useMailSelectionStore.getState().ids).toEqual([]);
  });
});
