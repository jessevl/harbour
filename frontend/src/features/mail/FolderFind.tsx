/**
 * @file FolderFind.tsx
 * @description "Find a folder": past 20 folders in all, a field heads the Accounts section; typing lists the matching folders of every visible account, each with its account, and Enter opens the first. Escape clears it.
 * Used by: MailAccountTree.
 */
import { useNavigate } from '@tanstack/react-router';
import type { MailAccount, MailFolder } from '@/api/mailTypes';
import { accountName } from '@/lib/mailAccounts';
import { findFolders } from '@/lib/mailPaneModel';
import { folderLabel } from '@/lib/mailSelect';
import { useMailPaneStore } from '@/stores/mailPaneStore';
import { useUIStore } from '@/stores/uiStore';
import type { FolderOps } from './FolderOps';
import { FolderLink } from './FolderLink';

const FIELD = 'h-8 w-full rounded-[var(--radius-tree)] border border-[var(--line-2)] bg-[var(--paper)] px-2 text-[13px] text-[var(--ink)] outline-none placeholder:text-[var(--ink-2)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

interface Scope {
  accounts: readonly MailAccount[];
  folders: Readonly<Record<string, readonly MailFolder[]>>;
}

export function FolderField({ query, onQuery, accounts, folders }: Scope & { query: string; onQuery: (query: string) => void }) {
  const navigate = useNavigate();
  const setDrawerOpen = useUIStore((s) => s.setDrawerOpen);
  return (
    <li className="px-1 pb-1">
      <input
        type="search"
        value={query}
        onChange={(event) => onQuery(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === 'Escape') onQuery('');
          if (event.key !== 'Enter') return;
          const first = findFolders(query, accounts, folders)[0];
          if (!first) return;
          event.preventDefault();
          onQuery('');
          setDrawerOpen(false);
          void navigate({ to: '/mail/folders/$folderId', params: { folderId: first.folder.id } });
        }}
        aria-label="Find a folder"
        placeholder="Find a folder"
        className={FIELD}
      />
    </li>
  );
}

export function FolderMatches({ query, accounts, folders, current, ops }: Scope & { query: string; current: string; ops: FolderOps }) {
  const pins = useMailPaneStore((s) => s.pins);
  const found = findFolders(query, accounts, folders);
  if (found.length === 0) return <li className="px-2 py-1.5 text-[13px] text-[var(--ink-2)]">No folder is called that.</li>;
  return (
    <>
      {found.map(({ folder, account }) => (
        <FolderLink key={folder.id} folder={folder} label={folderLabel(folder)} account={accountName(account)} current={current === folder.id} pinned={pins.includes(folder.id)} ops={ops} />
      ))}
    </>
  );
}
