/**
 * @file PinnedFolders.tsx
 * @description The Pinned section's rows: any folder of any account, in the order pinned, with the account added to the name when two pinned folders share one ("Receipts · Work"), then the person's saved searches (PinnedSearches). The section's heading is the section pane's.
 * Used by: the section pane for Mail, as a lazy chunk.
 */
import { useEffect } from 'react';
import { useLocation } from '@tanstack/react-router';
import { pinRows } from '@/lib/mailPaneModel';
import { useAuthStore } from '@/stores/authStore';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useMailPaneStore } from '@/stores/mailPaneStore';
import { FolderLink } from './FolderLink';
import { PinnedSearches } from './PinnedSearches';
import { useFolderOps } from './FolderOps';

export function PinnedFolders() {
  const { pathname } = useLocation();
  const me = useAuthStore((s) => s.me?.id ?? '');
  const { accounts, folders } = useMailAccountsStore();
  const pins = useMailPaneStore((s) => s.pins);
  const { ops, panel } = useFolderOps();
  useEffect(() => {
    useMailPaneStore.getState().load(me);
  }, [me]);
  // A pinned folder's account may not be open: its folders are asked for so the pin has a name.
  const ids = accounts.map((a) => a.id).join(',');
  useEffect(() => {
    for (const id of ids.split(',').filter(Boolean)) if (!useMailAccountsStore.getState().folders[id]) void useMailAccountsStore.getState().loadFolders(id);
  }, [ids, pins.length]);

  return (
    <>
      {pinRows(pins, accounts, folders).map(({ folder, label }) => (
        <FolderLink key={folder.id} folder={folder} label={label} current={pathname.startsWith(`/mail/folders/${folder.id}`)} pinned ops={ops} />
      ))}
      <PinnedSearches />
      {panel}
    </>
  );
}
