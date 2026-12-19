/**
 * @file mailPaneModel.ts
 * @description What the mail sidebar works out from the accounts and their folders, as pure functions: a folder tree with parents that fold, the path to a folder, which account a folder belongs to, the pinned folders with their account added when two share a name ("Receipts · Work"), "Find a folder" across the visible accounts once the list passes 20 folders, and the words for hidden accounts.
 * Used by: the mail sidebar (features/mail/MailAccountTree, PinnedFolders, FolderFind) and its tests.
 */
import type { MailAccount, MailFolder } from '@/api/mailTypes';
import { accountName } from '@/lib/mailAccounts';
import { folderLabel } from '@/lib/mailSelect';

/** Past this many folders in all, the Accounts section gets a "Find a folder" field. */
export const FIND_AFTER = 20;

export interface TreeRow {
  folder: MailFolder;
  depth: number;
  hasChildren: boolean;
  open: boolean;
}

/** The folders a person sees: each under its parent, a parent's children only while it is open (`openFolders`). A folder whose parent is not listed shows at the top. */
export function folderTree(folders: readonly MailFolder[], openFolders: Readonly<Record<string, true>>): TreeRow[] {
  const ids = new Set(folders.map((f) => f.id));
  const children = new Map<string, MailFolder[]>();
  for (const f of folders) {
    const parent = f.parent && ids.has(f.parent) && f.parent !== f.id ? f.parent : '';
    children.set(parent, [...(children.get(parent) ?? []), f]);
  }
  const out: TreeRow[] = [];
  const visit = (parent: string, depth: number) => {
    for (const folder of children.get(parent) ?? []) {
      const hasChildren = depth < 8 && (children.get(folder.id)?.length ?? 0) > 0;
      const open = hasChildren && openFolders[folder.id] === true;
      out.push({ folder, depth, hasChildren, open });
      if (open) visit(folder.id, depth + 1);
    }
  };
  visit('', 0);
  return out;
}

/** The ids above a folder, nearest parent last: the path that opens when the folder is the current one. */
export function ancestorsOf(folders: readonly MailFolder[], id: string): string[] {
  const byId = new Map(folders.map((f) => [f.id, f]));
  const path: string[] = [];
  let at = byId.get(id)?.parent ?? '';
  while (at && byId.has(at) && path.length < 9 && !path.includes(at)) {
    path.unshift(at);
    at = byId.get(at)?.parent ?? '';
  }
  return path;
}

/** The folder with this id in any account, or undefined while its account's folders are not loaded. */
export function findFolder(folders: Readonly<Record<string, readonly MailFolder[]>>, id: string): MailFolder | undefined {
  for (const list of Object.values(folders)) {
    const hit = list.find((f) => f.id === id);
    if (hit) return hit;
  }
  return undefined;
}

export interface PinRow {
  folder: MailFolder;
  account: MailAccount;
  /** "Receipts", or "Receipts · Work" when another pinned folder has the same name. */
  label: string;
}

/** The pinned folders in the order pinned. A pin whose folder is not (yet) known is left out, not forgotten. */
export function pinRows(pins: readonly string[], accounts: readonly MailAccount[], folders: Readonly<Record<string, readonly MailFolder[]>>): PinRow[] {
  const found: Array<{ folder: MailFolder; account: MailAccount }> = [];
  for (const id of pins) {
    const folder = findFolder(folders, id);
    const account = accounts.find((a) => a.id === folder?.account);
    if (folder && account) found.push({ folder, account });
  }
  const names = new Map<string, number>();
  for (const { folder } of found) names.set(folderLabel(folder), (names.get(folderLabel(folder)) ?? 0) + 1);
  return found.map(({ folder, account }) => ({ folder, account, label: (names.get(folderLabel(folder)) ?? 0) > 1 ? `${folderLabel(folder)} · ${accountName(account)}` : folderLabel(folder) }));
}

/** How many folders these accounts have in all. */
export function folderTotal(accounts: readonly MailAccount[], folders: Readonly<Record<string, readonly MailFolder[]>>): number {
  return accounts.reduce((sum, a) => sum + (folders[a.id]?.length ?? 0), 0);
}

export interface FoundFolder {
  folder: MailFolder;
  account: MailAccount;
}

/** Folders of the given accounts whose name contains the query (case and accents aside), in account order. */
export function findFolders(query: string, accounts: readonly MailAccount[], folders: Readonly<Record<string, readonly MailFolder[]>>): FoundFolder[] {
  const needle = plain(query);
  if (!needle) return [];
  const out: FoundFolder[] = [];
  for (const account of accounts) for (const folder of folders[account.id] ?? []) if (plain(folderLabel(folder)).includes(needle)) out.push({ folder, account });
  return out;
}

function plain(text: string): string {
  return text.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase().trim();
}

/** "1 hidden account", "2 hidden accounts". */
export function hiddenWords(count: number): string {
  return count === 1 ? '1 hidden account' : `${count} hidden accounts`;
}
