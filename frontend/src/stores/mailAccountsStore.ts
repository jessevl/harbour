/**
 * @file mailAccountsStore.ts
 * @description The mail accounts the signed-in person reads (their own, then the Home mailbox) and the folders of the one picked in the pane (made, renamed, deleted and indexed at the provider from here), with the state of each ("Indexing 4,200 of 18,311", "failing", "reconnect"). It follows `mail/<account>` so progress and states stay current, and adds an account in the two steps of Settings: find the settings for an address, then create it with the password (the sign-in test runs on the server before anything is saved).
 * Used by: the Mail pane, Settings › Mail accounts and the mail page.
 */
import { create } from 'zustand';
import { devtools } from 'zustand/middleware';
import { isNetworkError } from '@/sync/engine/utils';
import { dropAccount, loadAccounts, saveAccounts } from '@/sync/mail/deviceMail';
import { createAccount, createFolder, deleteAccount, emptyFolder, readAllInFolder, saveSignature, saveAliases, deleteFolder, discover, listAccounts, listFolders, patchFolder, signInFailure, subscribeMail, syncAccount, type NewAccount } from '@/api/mailApi';
import type { Discovered, MailAccount, MailAlias, MailFolder, SignInFailure } from '@/api/mailTypes';
import { responseStatus } from '@/api/calendarApi';

interface AccountsState {
  accounts: MailAccount[];
  loaded: boolean;
  failed: boolean;
  /** The server said mail is not for this person (a kid, a helper). */
  forbidden: boolean;
  folders: Record<string, MailFolder[]>;
  /** The account whose folders the pane lists; empty means the first. */
  picked: string;

  pick: (account: string) => void;
  /** Loads the accounts and follows their topics until the returned function runs. */
  start: () => () => void;
  reload: () => Promise<void>;
  loadFolders: (account: string) => Promise<void>;
  /** Folder changes at the provider; each resolves with an empty string, or what went wrong in words. */
  makeFolder: (account: string, name: string) => Promise<string>;
  renameFolder: (folder: MailFolder, name: string) => Promise<string>;
  removeFolder: (folder: MailFolder) => Promise<string>;
  indexFolder: (folder: MailFolder) => Promise<string>;
  /** Reads every unread message of a folder at the provider; '' when done, else the words to show. */
  readAllInFolder: (folder: MailFolder) => Promise<string>;
  /** Deletes everything in Trash or Spam at the provider for good; '' when done, else the words to show. */
  emptyFolder: (folder: MailFolder) => Promise<string>;
  /** The settings for an address; a `404` is `null` (the form then asks for the server details), any other failure is its `cause` for the form to put in words (Gmail's `422` says what to do). */
  find: (address: string) => Promise<{ found: Discovered | null; cause?: unknown }>;
  /** Adds an account; resolves with the account, or with the failure of the sign-in test, or with the `cause` for the form to put in words and mark the refused field. */
  add: (input: NewAccount) => Promise<{ account: MailAccount | null; failure: SignInFailure | null; cause?: unknown }>;
  remove: (account: MailAccount) => Promise<boolean>;
  /** Saves an account's signature; resolves with null, or with the `cause` for the field to put in words. */
  saveSignature: (account: string, signatureHtml: string) => Promise<{ cause: unknown } | null>;
  /** Replaces the account's extra addresses; null when saved, else why not (the server's refusal names the field). */
  saveAliases: (account: string, aliases: MailAlias[]) => Promise<{ cause: unknown } | null>;
  syncNow: (account: string) => Promise<void>;
}

let token = 0;

/** What a refused folder change says: the provider's refusal, the server's words, or the fallback. */
function folderProblem(error: unknown, fallback: string): string {
  if (responseStatus(error) === 502) return `${fallback} Your mail provider did not do it.`;
  return messageOf(error, fallback);
}

function messageOf(error: unknown, fallback: string): string {
  const response = error instanceof Error && 'response' in error && typeof error.response === 'object' && error.response !== null ? error.response : null;
  const message = response && 'message' in response && typeof response.message === 'string' ? response.message : '';
  return message || fallback;
}

export const useMailAccountsStore = create<AccountsState>()(
  devtools(
    (set, get) => {
      const reload = async () => {
        const mine = token;
        try {
          const accounts = await listAccounts();
          void saveAccounts(accounts);
          if (mine === token) set({ accounts, loaded: true, failed: false, forbidden: false }, false, 'loaded');
        } catch (error) {
          if (mine !== token) return;
          if (responseStatus(error) === 403) set({ accounts: [], loaded: true, forbidden: true }, false, 'forbidden');
          else {
            // No connection: the list the device kept, so the Mail page can show what it holds.
            const held = get().accounts.length === 0 && isNetworkError(error) ? await loadAccounts() : undefined;
            if (mine !== token) return;
            set({ ...(held ? { accounts: held } : {}), loaded: true, failed: (held ?? get().accounts).length === 0 }, false, 'failed');
          }
        }
      };

      return {
        accounts: [],
        loaded: false,
        failed: false,
        forbidden: false,
        folders: {},
        picked: '',

        reload,
        pick: (account) => set({ picked: account }, false, 'pick'),

        start: () => {
          token += 1;
          void reload();
          let timer: ReturnType<typeof setTimeout> | null = null;
          let stop: (() => void) | null = null;
          let topics = '';
          const follow = () => {
            const ids = get().accounts.map((a) => a.id);
            if (ids.join(',') === topics) return;
            topics = ids.join(',');
            stop?.();
            stop = subscribeMail(ids, () => {
              if (timer) clearTimeout(timer);
              timer = setTimeout(() => void reload(), 250);
            });
          };
          const unsubscribe = useMailAccountsStore.subscribe(follow);
          follow();
          return () => {
            token += 1;
            unsubscribe();
            stop?.();
            if (timer) clearTimeout(timer);
          };
        },

        loadFolders: async (account) => {
          try {
            const list = await listFolders(account);
            set((s) => ({ folders: { ...s.folders, [account]: list } }), false, 'folders');
          } catch {
            // The pane shows no folders until the next try.
          }
        },

        makeFolder: async (account, name) => {
          try {
            await createFolder(account, name.trim());
          } catch (error) {
            return folderProblem(error, 'The folder could not be made.');
          }
          await get().loadFolders(account);
          return '';
        },

        renameFolder: async (folder, name) => {
          try {
            await patchFolder(folder.id, { name: name.trim() });
          } catch (error) {
            return folderProblem(error, 'The folder could not be renamed.');
          }
          await get().loadFolders(folder.account);
          return '';
        },

        removeFolder: async (folder) => {
          try {
            await deleteFolder(folder.id);
          } catch (error) {
            return folderProblem(error, 'The folder could not be deleted.');
          }
          await get().loadFolders(folder.account);
          return '';
        },

        readAllInFolder: async (folder) => {
          try {
            await readAllInFolder(folder.id);
          } catch (error) {
            return folderProblem(error, 'The mail could not be marked as read.');
          }
          return '';
        },

        emptyFolder: async (folder) => {
          try {
            await emptyFolder(folder.id);
          } catch (error) {
            return folderProblem(error, 'The folder could not be emptied.');
          }
          await get().loadFolders(folder.account);
          return '';
        },

        indexFolder: async (folder) => {
          try {
            await patchFolder(folder.id, { indexed: true });
          } catch (error) {
            return folderProblem(error, 'Harbour could not start reading this folder.');
          }
          await get().loadFolders(folder.account);
          return '';
        },

        find: async (address) => {
          try {
            return { found: await discover(address) };
          } catch (error) {
            if (responseStatus(error) === 404) return { found: null };
            return { found: null, cause: error };
          }
        },

        add: async (input) => {
          try {
            const account = await createAccount(input);
            await reload();
            return { account, failure: null };
          } catch (error) {
            const failure = signInFailure(error);
            return failure ? { account: null, failure } : { account: null, failure, cause: error };
          }
        },

        remove: async (account) => {
          try {
            await deleteAccount(account.id, account.address);
          } catch {
            return false;
          }
          void dropAccount(account.id);
          await reload();
          return true;
        },

        saveSignature: async (account, signatureHtml) => {
          try {
            const saved = await saveSignature(account, signatureHtml);
            set((s) => ({ accounts: s.accounts.map((a) => (a.id === saved.id ? saved : a)) }), false, 'signature');
          } catch (error) {
            return { cause: error };
          }
          return null;
        },

        saveAliases: async (account, aliases) => {
          try {
            const saved = await saveAliases(account, aliases);
            set((s) => ({ accounts: s.accounts.map((a) => (a.id === saved.id ? saved : a)) }), false, 'aliases');
          } catch (error) {
            return { cause: error };
          }
          return null;
        },

        syncNow: async (account) => {
          try {
            await syncAccount(account);
          } catch {
            // The state on the row says what happened.
          }
          await reload();
        },
      };
    },
    { name: 'mailAccounts' },
  ),
);
