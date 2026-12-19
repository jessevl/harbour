/**
 * @file MailPage.tsx
 * @description Mail on the stage (`/mail/<box>`, `/mail/<box>/<thread>`, `/mail/folders/<folder>[/<thread>]`), and the list column (search, the Inbox's Updates row, the Updates view's way back to the Inbox (`/mail/updates`), or a folder's head, rows, the end) beside the open thread, with Reply, Archive, Move, the star, Mark unread, Move to Home mailbox and More in the docked bar (while threads are selected a floating pill at the bottom of the stage offers the bulk choices) and E, M, R, A, F, C, J, K, X, B and / on the keyboard (registered through useShortcut). When an action of the person's takes the open thread out of the list (Archive, a move, Spam, Trash, Snooze, Move to Home mailbox, a mute that puts it under Updates; from the bar, a key, a row's menu, the pill or a drop: mailLeave), the next thread opens, the one below or the one above at the end, as in a mail client; with nothing left the list shows alone. The crumb names the box, Updates or the folder. On a phone the Mail tab (a long press offers Select; the selection pill then floats above the tab bar) is the large title, the box (writing a mail is the tab bar's create button), the search field (the same results page and filters as the desktop), the Updates row at the top of the Inbox and the rows; a row opens the thread over the list with its findings first, and an action that takes it out of the list goes back to the list.
 The list column has a divider (Frameer's PaneSeparator) that resizes it, kept on this device (ui/paneWidths).
 * Used by: the `/mail/$box` and `/mail/folders/$folderId` routes, as a lazy chunk.
 */
import { useCallback, useEffect, useMemo, useRef } from 'react';
import { useNavigate, useParams } from '@tanstack/react-router';
import { useIsMobile } from '@frameer/shell/useShellMode';
import { boxPath, boxView, boxViewLabel, folderLabel, subjectOf, threadPath } from '@/lib/mailSelect';
import { placeOf } from '@/lib/mailSelection';
import { StageCrumb, useStageCreate, useStageTools } from '@frameer/shell/parts';
import { useOpenDraft } from '@/lib/useOpenDraft';
import { useMailAccountsStore } from '@/stores/mailAccountsStore';
import { useMailSelectionStore } from '@/stores/mailSelectionStore';
import { useMailStore, type MailView } from '@/stores/mailStore';
import { useShortcut } from '@/lib/shortcuts';
import { undoLast } from '@/lib/undoLast';
import { MailStatusLine } from './MailStatusLine';
import { useMailTools } from './useMailTools';
import { useThreadKeys } from './useThreadKeys';
import { useMoveOn } from './useMoveOn';
import { LIST_DEFAULT, useListColumn } from './listColumn';
import { PaneSeparator } from '@frameer/shell/parts';
import { useDrawnWidth, usePaneResize, usePaneWidth } from '@/ui/paneWidths';
import { MailSearchBox } from './MailSearchBox';
import { MailSelectionPill } from './MailSelectionPill';
import { ThreadList } from './ThreadList';
import { ThreadActionBar } from './ThreadActionBar';
import { ThreadPane } from './ThreadPane';

export function MailPage() {
  const params = useParams({ strict: false });
  const isMobile = useIsMobile();
  const navigate = useNavigate();
  const detail = useMailStore((s) => s.detail);
  const folder = typeof params.folderId === 'string' ? params.folderId : '';
  const segment = typeof params.box === 'string' ? params.box : undefined;
  const threadId = typeof params.threadId === 'string' ? params.threadId : null;

  const view = useMemo<MailView>(() => (folder ? { kind: 'folder', folder } : boxView(segment)), [folder, segment]);
  useEffect(() => {
    void useMailStore.getState().show(view);
  }, [view]);

  const leave = useCallback(() => {
    void navigate({ to: view.kind === 'folder' ? `/mail/folders/${view.folder}` : boxPath(view) });
  }, [navigate, view]);
  const open = detail && detail.thread.id === threadId ? detail.thread : null;
  const rows = useMailStore((s) => s.rows);
  const selectedIds = useMailSelectionStore((s) => s.ids);
  const selected = useMemo(() => rows.filter((r) => selectedIds.includes(r.id)), [rows, selectedIds]);
  const folders = useMailAccountsStore((s) => s.folders);
  const place = useMemo(() => placeOf(view, Object.values(folders).flat()), [view, folders]);
  const folderName = useMemo(() => {
    const found = folder ? Object.values(folders).flat().find((f) => f.id === folder) : undefined;
    return found ? folderLabel(found) : 'Folder';
  }, [folders, folder]);
  // A selection belongs to the list it was made in.
  useEffect(() => useMailSelectionStore.getState().clear(), [view]);
  // An action that takes the open thread out of the list opens the next one (a phone goes back to the list).
  useMoveOn(threadId, !isMobile, (next) => (next ? void navigate({ to: threadPath(view, next) }) : leave()));
  useStageTools(useMailTools(isMobile ? null : open, place));
  // On a phone Write a mail is the tab bar's create button.
  const { startNew } = useOpenDraft();
  const write = useCallback(() => void startNew(), [startNew]);
  useStageCreate(isMobile ? { label: 'Write a mail', run: write } : null);

  useShortcut('mail.undo', undoLast);
  useShortcut('mail.undoMod', undoLast);
  useThreadKeys(open);
  const column = useListColumn();
  const listWidth = usePaneWidth('mailList');
  const listResize = usePaneResize('mailList', 'Mail list width');
  const listBox = useRef<HTMLDivElement>(null);
  const listDrawn = useDrawnWidth(listBox);

  // On a phone the list is the Mail tab (the title "Mail" in the header row; the box (or the way back from Updates) and the density toggle share the list's first band); only an open thread names itself, which also gives the header its back button.
  const crumb = isMobile ? (open ? subjectOf(open.subject) : null) : view.kind === 'folder' ? folderName : boxViewLabel(view);

  if (isMobile) {
    // The list stays mounted, laid out and inert under an open thread, which covers it on the paper (scroll position and rows kept): Back and every action that takes the thread out of the list only take the cover away, not a mount of fifty rows, so the thread is gone and the list there inside a frame even on a slow phone, and the list comes back exactly as it was.
    return (
      <div className="relative h-full min-h-0">
        <StageCrumb label={crumb} />
        <div className="flex h-full min-h-0 flex-col" inert={threadId ? true : undefined} data-testid="phone-list">
          <div className="min-h-0 flex-1">
            <ThreadList
              view={view}
              openId={null}
              phone
              away={threadId !== null}
              head={<MailSearchBox />}
            />
          </div>
          <MailSelectionPill rows={selected} place={place} />
        </div>
        {threadId ? (
          <div className="paper-surface !absolute inset-0 flex min-h-0 flex-col bg-[var(--canvas)]" data-testid="phone-thread" data-open-thread={threadId}>
            <div className="min-h-0 flex-1">
              <ThreadPane thread={threadId} />
            </div>
            {open ? <ThreadActionBar thread={open} href={threadPath(view, open.id)} place={place} /> : null}
          </div>
        ) : null}
      </div>
    );
  }

  return (
    <div className="relative flex h-full min-h-0 flex-col">
      <StageCrumb label={crumb} />
      <div className="flex min-h-0 flex-1">
        <div ref={listBox} className={`relative flex ${column.className} flex-shrink-0 flex-col border-r border-[var(--line)]`} style={column.style}>
          <div className="px-4 pt-[calc(var(--stage-top)+12px)]">
            <MailSearchBox />
          </div>
          <div className="min-h-0 flex-1">
            <ThreadList view={view} openId={threadId} phone={false} />
          </div>
          {/* Until it is dragged the column follows the window; the separator starts from the width it has now. */}
          <PaneSeparator {...listResize} value={listWidth ?? listDrawn ?? LIST_DEFAULT} className="left-full" testId="list-separator" />
        </div>
        <div className="min-w-0 flex-1">
          {threadId ? (
            <ThreadPane thread={threadId} />
          ) : (
            <p className="px-10 pt-[calc(var(--stage-top)+28px)] text-sm text-[var(--ink-2)]">Choose a mail from the list to read it here.</p>
          )}
        </div>
      </div>
      <MailSelectionPill rows={selected} place={place} />
      <MailStatusLine />
    </div>
  );
}
