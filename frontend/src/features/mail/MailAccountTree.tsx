/**
 * @file MailAccountTree.tsx
 * @description The Accounts section of the mail sidebar: one row per account and the Home mailbox ("IMAP", "JMAP", "shared" in words; a state in words when the account is indexing, failing or needs its password again). An account opens in place to its folders as the provider has them, in their tree with subfolders that fold, and "New folder", which makes one at the provider; opening one account closes the other, and the account of the folder on the stage opens by itself. Right opens an account and Left closes it. A thread dropped on the Home mailbox moves into it. An account is hidden from its menu, and "2 hidden accounts" at the foot shows them again. Past 20 folders a "Find a folder" field heads the section.
 * Used by: MailPane (the section pane's Accounts group).
 */
import { Fragment, useEffect, useState } from 'react';
import { useOpenDraft } from '@/lib/useOpenDraft';
import { useLocation, useNavigate } from '@tanstack/react-router';
import { ChromeIcon, useContextMenu } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { MailAccount } from '@/api/mailTypes';
import { accountLine, accountName } from '@/lib/mailAccounts';
import { FIND_AFTER, ancestorsOf, findFolder, folderTotal, folderTree, hiddenWords } from '@/lib/mailPaneModel';
import { folderLabel } from '@/lib/mailSelect';
import { useAuthStore } from '@/stores/authStore';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useMailPaneStore } from '@/stores/mailPaneStore';
import { useHomeDrop } from '@/lib/dnd/useMailDrops';
import { FolderField, FolderMatches } from './FolderFind';
import { FolderLink, NewFolderRow } from './FolderLink';
import { useFolderOps, type FolderOps } from './FolderOps';
import { accountMenu } from './paneMenus';
import { PANE_IDLE, PANE_ROW } from './paneStyles';

/** The folder id of a `/mail/folders/<id>` path, or empty. */
function folderOfPath(pathname: string): string {
  return /^\/mail\/folders\/([^/]+)/.exec(pathname)?.[1] ?? '';
}

function AccountRow({ account, open }: { account: MailAccount; open: boolean }) {
  const navigate = useNavigate();
  const { startNew } = useOpenDraft();
  const pane = useMailPaneStore.getState;
  const drop = useHomeDrop(account.home);
  const menu = useContextMenu(
    () =>
      accountMenu(account, open, {
        toggleFolders: () => pane().toggleAccount(account.id),
        write: () => void startNew(account.id),
        hide: () => pane().hide(account.id),
        reconnect: () => void navigate({ to: '/settings/$section', params: { section: 'mail-accounts' } }),
        settings: () => void navigate({ to: '/settings/$section', params: { section: 'mail-accounts' } }),
      }),
    { label: `Actions for ${accountName(account)}` },
  );
  const { triggerProps } = menu;
  return (
    <li
      {...triggerProps}
      {...drop}
      onKeyDown={(event) => {
        if (event.target instanceof Node && event.currentTarget.contains(event.target)) {
          if (event.key === 'ArrowRight' && !open) {
            event.preventDefault();
            pane().toggleAccount(account.id);
          } else if (event.key === 'ArrowLeft' && open) {
            event.preventDefault();
            pane().toggleAccount(account.id);
          }
        }
        triggerProps.onKeyDown(event);
      }}
    >
      <button type="button" aria-expanded={open} onClick={() => pane().toggleAccount(account.id)} className={`${PANE_ROW} w-full ${PANE_IDLE} ${menu.isOpen ? 'ring-2 ring-[var(--coral-line)]' : ''}`}>
        <LineIcon name={account.home ? 'family' : 'mail'} size={18} className="flex-shrink-0" />
        <span className="min-w-0 flex-1 truncate">{accountName(account)}</span>
        <span className="text-[12.5px] text-[var(--ink-2)]">{accountLine(account)}</span>
        <ChromeIcon name={open ? 'chevronDown' : 'chevronRight'} size={14} className="flex-shrink-0 text-[var(--ink-2)]" />
      </button>
      {menu.menu}
    </li>
  );
}

/** An open account's folders, then "New folder". */
function AccountFolders({ account, current, ops }: { account: MailAccount; current: string; ops: FolderOps }) {
  const folders = useMailAccountsStore((s) => s.folders[account.id]);
  const openFolders = useMailPaneStore((s) => s.openFolders);
  const pins = useMailPaneStore((s) => s.pins);
  return (
    <li>
      <ul aria-label={`Folders of ${accountName(account)}`} className="flex flex-col gap-0.5 pl-3">
        {folderTree(folders ?? [], openFolders).map(({ folder, depth, hasChildren, open }) => (
          <FolderLink key={folder.id} folder={folder} label={folderLabel(folder)} depth={depth} current={current === folder.id} fold={hasChildren ? { open } : undefined} pinned={pins.includes(folder.id)} ops={ops} />
        ))}
        <NewFolderRow onClick={() => ops.newFolder(account.id)} />
      </ul>
    </li>
  );
}

export function MailAccounts() {
  const { pathname } = useLocation();
  const me = useAuthStore((s) => s.me?.id ?? '');
  const { accounts, folders } = useMailAccountsStore();
  const { open, hidden } = useMailPaneStore();
  const [query, setQuery] = useState('');
  const { ops, panel } = useFolderOps();
  const current = folderOfPath(pathname);

  useEffect(() => {
    useMailPaneStore.getState().load(me);
  }, [me]);
  const ids = accounts.map((a) => a.id).join(',');
  useEffect(() => {
    for (const id of ids.split(',').filter(Boolean)) if (!useMailAccountsStore.getState().folders[id]) void useMailAccountsStore.getState().loadFolders(id);
  }, [ids]);

  // The account of the folder on the stage opens by itself, with the path to it, when the stage's folder changes.
  const stageFolder = findFolder(folders, current)?.id ?? '';
  const stageAccount = findFolder(folders, current)?.account ?? '';
  useEffect(() => {
    if (!stageFolder) return;
    const list = useMailAccountsStore.getState().folders[stageAccount] ?? [];
    useMailPaneStore.getState().reveal(stageAccount, ancestorsOf(list, stageFolder));
  }, [stageFolder, stageAccount]);

  const shown = accounts.filter((a) => !hidden.includes(a.id));
  const hiddenCount = accounts.length - shown.length;
  const searching = query.trim() !== '';
  return (
    <>
      {folderTotal(shown, folders) > FIND_AFTER ? <FolderField query={query} onQuery={setQuery} accounts={shown} folders={folders} /> : null}
      {searching ? (
        <FolderMatches query={query} accounts={shown} folders={folders} current={current} ops={ops} />
      ) : (
        shown.map((account) => (
          <Fragment key={account.id}>
            <AccountRow account={account} open={open === account.id} />
            {open === account.id ? <AccountFolders account={account} current={current} ops={ops} /> : null}
          </Fragment>
        ))
      )}
      {panel}
      {hiddenCount > 0 ? (
        <li>
          <button
            type="button"
            onClick={() => {
              for (const id of hidden) useMailPaneStore.getState().show(id);
            }}
            className={`${PANE_ROW} w-full ${PANE_IDLE} text-[var(--ink-2)]`}
          >
            <span className="min-w-0 flex-1 truncate">{hiddenWords(hiddenCount)}</span>
            <span className="text-[12.5px]">Show</span>
          </button>
        </li>
      ) : null}
    </>
  );
}
