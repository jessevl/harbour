/**
 * @file paneMenus.ts
 * @description The right-click menus of the mail sidebar's folders and accounts, each a pure function from the thing and what is true of it to the items (every item with a line icon). Items a person may not use are left out, not disabled: a folder the provider made (Inbox, Sent, …) cannot be renamed or deleted here, and only Trash and Spam can be emptied.
 * Used by: MailAccountTree, PinnedFolders (through useContextMenu).
 */
import type { ContextMenuItem } from '@frameer/components';
import type { MailAccount, MailFolder } from '@/api/mailTypes';

export interface FolderMenuActions {
  open: () => void;
  togglePin: () => void;
  newInside: () => void;
  markAllRead: () => void;
  empty: () => void;
  rename: () => void;
  remove: () => void;
}

/** Open — Pin to the top or Unpin — New folder inside…, Mark all as read — Empty Trash… or Empty Spam… (danger, only on those two) — Rename… — Delete folder… (danger). */
export function folderMenu(folder: Pick<MailFolder, 'role'>, pinned: boolean, actions: FolderMenuActions): ContextMenuItem[] {
  const own = folder.role === '';
  const items: ContextMenuItem[] = [
    { id: 'open', label: 'Open', line: 'open', onClick: actions.open },
    { id: 'pin', label: pinned ? 'Unpin' : 'Pin to the top', line: 'pin', onClick: actions.togglePin, divider: true },
    { id: 'new-inside', label: 'New folder inside…', line: 'newfolder', onClick: actions.newInside, divider: true },
    { id: 'mark-read', label: 'Mark all as read', line: 'markread', onClick: actions.markAllRead },
  ];
  if (folder.role === 'trash' || folder.role === 'junk') {
    items.push({ id: 'empty', label: folder.role === 'trash' ? 'Empty Trash…' : 'Empty Spam…', line: 'trash', onClick: actions.empty, variant: 'danger', divider: true });
  }
  if (own) {
    items.push({ id: 'rename', label: 'Rename…', line: 'rename', onClick: actions.rename });
    items.push({ id: 'delete', label: 'Delete folder…', line: 'trash', onClick: actions.remove, variant: 'danger', divider: true });
  }
  return items;
}

export interface AccountMenuActions {
  toggleFolders: () => void;
  write: () => void;
  hide: () => void;
  reconnect: () => void;
  settings: () => void;
}

/** Show folders or Hide folders — Write from this account — Hide from the sidebar — Reconnect (when failing) · Account settings. */
export function accountMenu(account: Pick<MailAccount, 'state'>, open: boolean, actions: AccountMenuActions): ContextMenuItem[] {
  const items: ContextMenuItem[] = [
    { id: 'folders', label: open ? 'Hide folders' : 'Show folders', line: 'folder', onClick: actions.toggleFolders },
    { id: 'write', label: 'Write from this account', line: 'write', onClick: actions.write, divider: true },
    { id: 'hide', label: 'Hide from the sidebar', line: 'hide', onClick: actions.hide, divider: true },
  ];
  const failing = account.state === 'failing' || account.state === 'reconnect' || account.state === 'disconnected';
  if (failing) items.push({ id: 'reconnect', label: 'Reconnect', line: 'sync', onClick: actions.reconnect, divider: true });
  items.push({ id: 'settings', label: 'Account settings', line: 'settings', onClick: actions.settings, divider: !failing });
  return items;
}
