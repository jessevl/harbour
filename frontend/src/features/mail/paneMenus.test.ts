/**
 * @file paneMenus.test.ts
 * @description The folder and account menus of the mail sidebar: their items in order, a folder the provider made has no Rename or Delete, Pin turns into Unpin, and Reconnect only shows for an account that is failing.
 */
import { describe, expect, it, vi } from 'vitest';
import { accountMenu, folderMenu } from './paneMenus';

const none = { open: vi.fn(), togglePin: vi.fn(), newInside: vi.fn(), markAllRead: vi.fn(), empty: vi.fn(), rename: vi.fn(), remove: vi.fn() };
const acts = { toggleFolders: vi.fn(), write: vi.fn(), hide: vi.fn(), reconnect: vi.fn(), settings: vi.fn() };

describe('folderMenu', () => {
  it('lists Open, Pin, New folder inside, Rename and Delete for a folder of the person’s own', () => {
    const items = folderMenu({ role: '' }, false, none);
    expect(items.map((i) => i.label)).toEqual(['Open', 'Pin to the top', 'New folder inside…', 'Mark all as read', 'Rename…', 'Delete folder…']);
    expect(items.at(-1)?.variant).toBe('danger');
  });

  it('leaves out Rename and Delete for a folder the provider made, and says Unpin when pinned', () => {
    expect(folderMenu({ role: 'inbox' }, true, none).map((i) => i.label)).toEqual(['Open', 'Unpin', 'New folder inside…', 'Mark all as read']);
  });

  it('offers Empty on Trash and Spam only, in danger, and runs it', () => {
    const trash = folderMenu({ role: 'trash' }, false, none);
    expect(trash.map((i) => i.label)).toEqual(['Open', 'Pin to the top', 'New folder inside…', 'Mark all as read', 'Empty Trash…']);
    expect(folderMenu({ role: 'junk' }, false, none).at(-1)?.label).toBe('Empty Spam…');
    for (const role of ['inbox', 'sent', 'archive', 'drafts', ''] as const) expect(folderMenu({ role }, false, none).some((i) => i.id === 'empty')).toBe(false);
    const empty = trash.at(-1);
    expect(empty?.variant).toBe('danger');
    empty?.onClick();
    expect(none.empty).toHaveBeenCalled();
  });

  it('marks every message of the folder as read', () => {
    folderMenu({ role: 'inbox' }, false, none).find((i) => i.id === 'mark-read')?.onClick();
    expect(none.markAllRead).toHaveBeenCalled();
  });

  it('runs the action of the item', () => {
    folderMenu({ role: '' }, false, none).find((i) => i.id === 'rename')?.onClick();
    expect(none.rename).toHaveBeenCalled();
  });
});

describe('accountMenu', () => {
  it('shows or hides the folders by whether the account is open', () => {
    expect(accountMenu({ state: 'ok' }, false, acts).map((i) => i.label)).toEqual(['Show folders', 'Write from this account', 'Hide from the sidebar', 'Account settings']);
    expect(accountMenu({ state: 'ok' }, true, acts)[0]?.label).toBe('Hide folders');
  });

  it('adds Reconnect for an account that is failing or needs its password', () => {
    for (const state of ['failing', 'reconnect'] as const) expect(accountMenu({ state }, false, acts).map((i) => i.label)).toContain('Reconnect');
  });
});

describe('pane menus: icons', () => {
  it('gives every item a line icon', () => {
    const all = [...folderMenu({ role: '' }, false, none), ...folderMenu({ role: 'trash' }, false, none), ...accountMenu({ state: 'failing' }, true, acts)];
    expect(all.filter((i) => !i.line).map((i) => i.id)).toEqual([]);
  });
});
