/**
 * @file FolderHead.tsx
 * @description The head of a folder's list: its name, and for a folder of the person's own (no role) Rename and Delete, done at the provider. Delete asks first and says that the mail in it goes too. A folder Harbour does not read yet says so and offers "Read this folder". What went wrong is said in words.
 * Used by: the thread list of a folder.
 */
import { useState } from 'react';
import { useNavigate } from '@tanstack/react-router';
import type { MailFolder } from '@/api/mailTypes';
import { folderLabel } from '@/lib/mailSelect';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useMailStore } from '@/stores/mailStore';

const BUTTON = 'h-8 rounded-full border border-[var(--line-2)] bg-[var(--paper)] px-3 text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-60';
const ACTION = 'h-8 rounded-full bg-[var(--coral-strong)] px-3 text-[13px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-60';

function useFolder(id: string): MailFolder | undefined {
  return useMailAccountsStore((s) => Object.values(s.folders).flat().find((f) => f.id === id));
}

export function FolderHead({ folder: id }: { folder: string }) {
  const folder = useFolder(id);
  const navigate = useNavigate();
  const [mode, setMode] = useState<'idle' | 'rename' | 'delete'>('idle');
  const [name, setName] = useState('');
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState('');
  if (!folder) return null;

  const run = async (work: () => Promise<string>, done: () => void) => {
    setBusy(true);
    const message = await work();
    setBusy(false);
    setProblem(message);
    if (!message) done();
  };
  const own = folder.role === '';

  return (
    <div className="flex flex-col gap-2 pt-4" data-testid="folder-head">
      {mode === 'rename' ? (
        <form
          className="flex items-center gap-2"
          onSubmit={(event) => {
            event.preventDefault();
            if (name.trim()) void run(() => useMailAccountsStore.getState().renameFolder(folder, name), () => setMode('idle'));
          }}
        >
          <input autoFocus value={name} onChange={(event) => setName(event.target.value)} aria-label="New name of the folder" maxLength={200} className="h-8 min-w-0 flex-1 rounded-[var(--radius-tree)] border border-[var(--line-2)] bg-[var(--paper)] px-2 text-sm text-[var(--ink)] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]" />
          <button type="submit" disabled={busy || !name.trim()} className={ACTION}>
            Rename
          </button>
          <button type="button" onClick={() => setMode('idle')} className={BUTTON}>
            Cancel
          </button>
        </form>
      ) : (
        <div className="flex items-center gap-2">
          <h2 className="min-w-0 flex-1 truncate text-[17px] font-[650] text-[var(--ink)]">{folderLabel(folder)}</h2>
          {own && mode === 'idle' ? (
            <>
              <button
                type="button"
                onClick={() => {
                  setName(folder.name);
                  setProblem('');
                  setMode('rename');
                }}
                className={BUTTON}
              >
                Rename
              </button>
              <button
                type="button"
                onClick={() => {
                  setProblem('');
                  setMode('delete');
                }}
                className={BUTTON}
              >
                Delete
              </button>
            </>
          ) : null}
        </div>
      )}
      {mode === 'delete' ? (
        <div role="alertdialog" aria-label={`Delete ${folder.name}`} className="flex flex-col gap-2 rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-3">
          <p className="text-[13.5px] text-[var(--ink)]">Delete “{folder.name}” at your provider? The mail in it is deleted too.</p>
          <div className="flex gap-2">
            <button
              type="button"
              disabled={busy}
              onClick={() =>
                void run(
                  () => useMailAccountsStore.getState().removeFolder(folder),
                  () => void navigate({ to: '/mail/$box', params: { box: 'inbox' } }),
                )
              }
              className={ACTION}
            >
              Delete the folder
            </button>
            <button type="button" onClick={() => setMode('idle')} className={BUTTON}>
              Keep it
            </button>
          </div>
        </div>
      ) : null}
      {!folder.indexed ? (
        <div className="flex flex-wrap items-center gap-2 text-[13px] text-[var(--ink-2)]" data-testid="folder-not-read">
          <span>Harbour does not read this folder yet.</span>
          <button type="button" disabled={busy} onClick={() => void run(() => useMailAccountsStore.getState().indexFolder(folder), () => void useMailStore.getState().refresh())} className={BUTTON}>
            Read this folder
          </button>
        </div>
      ) : null}
      {problem ? (
        <p role="alert" className="text-[13px] text-[var(--ink-2)]">
          {problem}
        </p>
      ) : null}
    </div>
  );
}
