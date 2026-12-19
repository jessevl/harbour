/**
 * @file FolderLink.tsx
 * @description One folder row of the mail sidebar, under its account, in Pinned or among Find a folder's matches: a link that is current in coral, a fold button when it has subfolders (Right opens and Left closes on the row), the count of a folder Harbour reads, a pin that shows on hover and on focus, and the folder's right-click menu (Open, Pin or Unpin, New folder inside, Mark all as read, Empty for Trash and Spam, Rename, Delete).
 * Used by: MailAccountTree, PinnedFolders, FolderFind.
 */
import { useNavigate } from '@tanstack/react-router';
import { ChromeIcon, useContextMenu } from '@frameer/components';
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';
import { AppLink } from '@frameer/shell/AppLink';
import type { MailFolder } from '@/api/mailTypes';
import { useFolderDrop } from '@/lib/dnd/useMailDrops';
import { useMailPaneStore } from '@/stores/mailPaneStore';
import { useUIStore } from '@/stores/uiStore';
import type { FolderOps } from './FolderOps';
import { folderMenu } from './paneMenus';
import { PANE_CURRENT, PANE_IDLE, PANE_ROW, PANE_TINY } from './paneStyles';

const FOLDER_ICON: Record<string, LineName> = { inbox: 'inbox', archive: 'archive', sent: 'upload', drafts: 'journal', trash: 'trash', junk: 'shield' };

export interface FolderLinkProps {
  folder: MailFolder;
  label: string;
  /** The account's name, quiet after the label (Pinned and Find a folder). */
  account?: string;
  depth?: number;
  current: boolean;
  /** Set for a folder that has subfolders: whether they show. */
  fold?: { open: boolean };
  pinned: boolean;
  ops: FolderOps;
}

export function FolderLink({ folder, label, account, depth = 0, current, fold, pinned, ops }: FolderLinkProps) {
  const navigate = useNavigate();
  const setDrawerOpen = useUIStore((s) => s.setDrawerOpen);
  const pane = useMailPaneStore.getState;
  const menu = useContextMenu(
    () =>
      folderMenu(folder, pinned, {
        open: () => {
          setDrawerOpen(false);
          void navigate({ to: '/mail/folders/$folderId', params: { folderId: folder.id } });
        },
        togglePin: () => (pinned ? pane().unpin(folder.id) : pane().pin(folder.id)),
        newInside: () => {
          pane().setFolderOpen(folder.id, true);
          ops.newFolder(folder.account, folder.id);
        },
        markAllRead: () => ops.markAllRead(folder),
        empty: () => ops.empty(folder),
        rename: () => ops.rename(folder),
        remove: () => ops.remove(folder),
      }),
    { label: `Actions for ${label}` },
  );
  const { triggerProps } = menu;
  const drop = useFolderDrop(folder);

  return (
    <li
      {...triggerProps}
      {...drop}
      onKeyDown={(event) => {
        // The menu is portalled but its keys bubble through React: only keys from this row's own controls fold it.
        if (fold && event.target instanceof Node && event.currentTarget.contains(event.target)) {
          if (event.key === 'ArrowRight' && !fold.open) {
            event.preventDefault();
            pane().setFolderOpen(folder.id, true);
          } else if (event.key === 'ArrowLeft' && fold.open) {
            event.preventDefault();
            pane().setFolderOpen(folder.id, false);
          }
        }
        triggerProps.onKeyDown(event);
      }}
      className="group relative flex items-center"
      style={depth > 0 ? { paddingLeft: depth * 14 } : undefined}
    >
      {fold ? (
        <button type="button" aria-expanded={fold.open} aria-label={`${fold.open ? 'Close' : 'Open'} ${label}`} onClick={() => pane().setFolderOpen(folder.id, !fold.open)} className={PANE_TINY}>
          <ChromeIcon name={fold.open ? 'chevronDown' : 'chevronRight'} size={14} />
        </button>
      ) : (
        <span aria-hidden="true" className="w-6 flex-shrink-0" />
      )}
      <AppLink
        href={`/mail/folders/${folder.id}`}
        aria-current={current ? 'page' : undefined}
        onClick={() => setDrawerOpen(false)}
        className={`${PANE_ROW} min-w-0 flex-1 ${current ? PANE_CURRENT : PANE_IDLE} ${menu.isOpen ? 'ring-2 ring-[var(--coral-line)]' : ''}`}
      >
        <LineIcon name={FOLDER_ICON[folder.role] ?? 'folder'} size={18} className="flex-shrink-0" />
        <span className="min-w-0 flex-1 truncate">{label}</span>
        {account ? <span className="max-w-[40%] truncate text-[12.5px] text-[var(--ink-2)]">{account}</span> : null}
        {folder.indexed && !account ? <span data-count className="text-[13px] tabular-nums text-[var(--ink-2)]">{folder.count}</span> : null}
      </AppLink>
      <button
        type="button"
        aria-label={`${pinned ? 'Unpin' : 'Pin'} ${label}`}
        aria-pressed={pinned}
        onClick={() => (pinned ? pane().unpin(folder.id) : pane().pin(folder.id))}
        className={`${PANE_TINY} absolute right-1 bg-[var(--paper)] opacity-0 group-hover:opacity-100 focus-visible:opacity-100`}
      >
        <ChromeIcon name="pin" size={13} />
      </button>
      {menu.menu}
    </li>
  );
}

/** The "New folder" row at the foot of an open account. */
export function NewFolderRow({ onClick }: { onClick: () => void }) {
  return (
    <li>
      <button type="button" onClick={onClick} className={`${PANE_ROW} w-full ${PANE_IDLE} text-[var(--ink-2)]`}>
        <ChromeIcon name="plus" size={16} className="flex-shrink-0" />
        <span className="min-w-0 flex-1 truncate">New folder</span>
      </button>
    </li>
  );
}
