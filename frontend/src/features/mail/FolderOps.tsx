/**
 * @file FolderOps.tsx
 * @description What the folder menus start in the mail sidebar: a new folder (in an account or inside a folder), Rename, Delete folder, Mark all as read and Empty Trash or Spam. `useFolderOps` returns the three actions and the inline form or confirmation they open, drawn under the list that called them. Each change is made at the provider and the answer is said in words; Delete says that the provider deletes the mail in it too; Empty says how many mails go and that it is for good.
 * Used by: MailAccountTree and PinnedFolders.
 */
import { useState, type ReactNode } from 'react';
import { useLocation, useNavigate } from '@tanstack/react-router';
import { responseStatus } from '@/api/calendarApi';
import { createFolder } from '@/api/mailApi';
import type { MailFolder } from '@/api/mailTypes';
import { folderLabel } from '@/lib/mailSelect';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useMailPaneStore } from '@/stores/mailPaneStore';

export interface FolderOps {
  /** A folder at the top of an account, or inside `parent`. */
  newFolder: (account: string, parent?: string) => void;
  rename: (folder: MailFolder) => void;
  remove: (folder: MailFolder) => void;
  /** Reads every unread message of the folder; a failure is said in the panel. */
  markAllRead: (folder: MailFolder) => void;
  /** Trash or Spam: asks first, then deletes everything in it at the provider for good. */
  empty: (folder: MailFolder) => void;
}

type Pending = { kind: 'new'; account: string; parent: string } | { kind: 'rename'; folder: MailFolder } | { kind: 'delete'; folder: MailFolder } | { kind: 'empty'; folder: MailFolder } | { kind: 'notice'; text: string };

const FIELD = 'h-8 min-w-0 flex-1 rounded-[var(--radius-tree)] border border-[var(--line-2)] bg-[var(--paper)] px-2 text-[13px] text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const ACTION = 'h-8 rounded-full bg-[var(--coral-strong)] px-3 text-[12.5px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-60';
const PLAIN = 'h-8 rounded-full border border-[var(--line-2)] bg-[var(--paper)] px-3 text-[12.5px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

function problemWords(error: unknown, fallback: string): string {
  return responseStatus(error) === 502 ? `${fallback} Your mail provider did not do it.` : fallback;
}

export function useFolderOps(): { ops: FolderOps; panel: ReactNode } {
  const [pending, setPending] = useState<Pending | null>(null);
  const [name, setName] = useState('');
  const [problem, setProblem] = useState('');
  const [busy, setBusy] = useState(false);
  const navigate = useNavigate();
  const { pathname } = useLocation();

  const begin = (next: Pending, text: string) => {
    setPending(next);
    setName(text);
    setProblem('');
  };
  const ops: FolderOps = {
    newFolder: (account, parent = '') => begin({ kind: 'new', account, parent }, ''),
    rename: (folder) => begin({ kind: 'rename', folder }, folder.name),
    remove: (folder) => begin({ kind: 'delete', folder }, ''),
    empty: (folder) => begin({ kind: 'empty', folder }, ''),
    markAllRead: (folder) => {
      void useMailAccountsStore
        .getState()
        .readAllInFolder(folder)
        .then((message) => {
          if (message) begin({ kind: 'notice', text: message }, '');
        });
    },
  };

  const run = async (work: () => Promise<string>, done: () => void) => {
    setBusy(true);
    const message = await work();
    setBusy(false);
    setProblem(message);
    if (!message) {
      setPending(null);
      done();
    }
  };

  if (!pending) return { ops, panel: null };
  const stores = useMailAccountsStore.getState();
  const cancel = () => setPending(null);

  if (pending.kind === 'notice') {
    return {
      ops,
      panel: (
        <li role="alert" className="flex flex-col gap-2 rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-2.5">
          <p className="text-[13px] text-[var(--ink)]">{pending.text}</p>
          <div className="flex gap-2">
            <button type="button" onClick={cancel} className={PLAIN}>
              OK
            </button>
          </div>
        </li>
      ),
    };
  }

  if (pending.kind === 'empty') {
    const { folder } = pending;
    const label = folderLabel(folder);
    const many = folder.count === 1 ? '1 mail' : `${folder.count} mails`;
    return {
      ops,
      panel: (
        <li role="alertdialog" aria-label={`Empty ${label}`} className="flex flex-col gap-2 rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-2.5">
          <p className="text-[13px] text-[var(--ink)]">Delete {many} from “{label}” at your provider for good? Everything in it goes, and this cannot be undone.</p>
          <div className="flex gap-2">
            <button type="button" disabled={busy} className={ACTION} onClick={() => void run(() => stores.emptyFolder(folder), () => undefined)}>
              Delete {many}
            </button>
            <button type="button" onClick={cancel} className={PLAIN}>
              Keep them
            </button>
          </div>
          {problem ? <p role="alert" className="text-[12px] text-[var(--ink-2)]">{problem}</p> : null}
        </li>
      ),
    };
  }

  if (pending.kind === 'delete') {
    const { folder } = pending;
    const label = folderLabel(folder);
    return {
      ops,
      panel: (
        <li role="alertdialog" aria-label={`Delete ${label}`} className="flex flex-col gap-2 rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-2.5">
          <p className="text-[13px] text-[var(--ink)]">Delete “{label}” at your provider? The mail in it is deleted too.</p>
          <div className="flex gap-2">
            <button
              type="button"
              disabled={busy}
              className={ACTION}
              onClick={() =>
                void run(
                  () => stores.removeFolder(folder),
                  () => {
                    useMailPaneStore.getState().unpin(folder.id);
                    if (pathname.startsWith(`/mail/folders/${folder.id}`)) void navigate({ to: '/mail/$box', params: { box: 'inbox' } });
                  },
                )
              }
            >
              Delete the folder
            </button>
            <button type="button" onClick={cancel} className={PLAIN}>
              Keep it
            </button>
          </div>
          {problem ? <p role="alert" className="text-[12px] text-[var(--ink-2)]">{problem}</p> : null}
        </li>
      ),
    };
  }

  const renaming = pending.kind === 'rename';
  const submit = () => {
    if (!name.trim() || busy) return;
    if (pending.kind === 'rename') {
      void run(() => stores.renameFolder(pending.folder, name), () => undefined);
      return;
    }
    const { account, parent } = pending;
    void run(
      async () => {
        try {
          await createFolder(account, name.trim(), parent);
        } catch (error) {
          return problemWords(error, 'The folder could not be made.');
        }
        await stores.loadFolders(account);
        return '';
      },
      () => {
        if (parent) useMailPaneStore.getState().setFolderOpen(parent, true);
      },
    );
  };
  return {
    ops,
    panel: (
      <li className="flex flex-col gap-1 px-1 py-1">
        <form
          className="flex items-center gap-1.5"
          onSubmit={(event) => {
            event.preventDefault();
            submit();
          }}
        >
          <input
            autoFocus
            value={name}
            onChange={(event) => setName(event.target.value)}
            onKeyDown={(event) => {
              if (event.key === 'Escape') cancel();
            }}
            aria-label={renaming ? 'New name of the folder' : 'Name of the new folder'}
            placeholder="Folder name"
            maxLength={200}
            className={FIELD}
          />
          <button type="submit" disabled={busy || !name.trim()} className={ACTION}>
            {renaming ? 'Rename' : 'Make'}
          </button>
        </form>
        {problem ? <p role="alert" className="px-1 text-[12px] text-[var(--ink-2)]">{problem}</p> : null}
      </li>
    ),
  };
}
