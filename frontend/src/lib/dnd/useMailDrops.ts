/**
 * @file useMailDrops.ts
 * @description The mail drop targets as hooks: a thread (or the whole selection, when the dragged thread is one of several selected) onto a folder row (moves it at the provider), onto the Inbox's Updates row or the Updates view's way back to the Inbox (shows it there; the toast offers "Always for this sender"), and onto Archive, Spam or Trash under All accounts (each with Undo), and onto the Home mailbox's row (Move to Home mailbox). The rules are in dropRules; what a drop does is in mailDropActions, loaded on the drop so the rail does not carry the mail store.
 * Used by: FolderLink, the Updates row and the Updates view's Inbox link (UpdatesRow), and the section pane's mail rows.
 */
import type { ChipFilter, MailFolder } from '@/api/mailTypes';
import { boxDrop, chipDrop, folderDrop, homeDrop, type BoxDrop } from './dropRules';
import { useDropTarget, type DropTargetProps } from './useDnd';

const actions = () => import('./mailDropActions');

/** A folder row of the sidebar (and Pinned, and Find a folder). */
export function useFolderDrop(folder: MailFolder): DropTargetProps {
  return useDropTarget({
    id: `folder:${folder.id}`,
    verdict: (payload) => (payload.kind === 'thread' ? folderDrop(payload.thread, folder) : null),
    onDrop: (payload) => {
      if (payload.kind !== 'thread') return;
      const drop = folderDrop(payload.thread, folder);
      if (drop.refused) return;
      void actions().then((a) => a.dropOnFolder(payload.thread, drop.move));
    },
  });
}

/** The Home mailbox's row of the sidebar (a thread, or the selection, moves into it); `active` is false for any other account's row (a hook is always called). */
export function useHomeDrop(active: boolean): DropTargetProps {
  return useDropTarget({
    id: 'home-mailbox',
    verdict: (payload) => (payload.kind === 'thread' && active ? homeDrop(payload.thread) : null),
    onDrop: (payload) => {
      if (payload.kind !== 'thread' || !active || homeDrop(payload.thread).refused) return;
      void actions().then((a) => a.dropOnHome(payload.thread));
    },
  });
}

/** Inbox, Archive, Spam and Trash under All accounts; null for any other row (a hook is always called). */
export function useBoxDrop(box: BoxDrop | null): DropTargetProps {
  return useDropTarget({
    id: `box:${box}`,
    verdict: (payload) => (payload.kind === 'thread' && box ? boxDrop(payload.thread, box) : null),
    onDrop: (payload) => {
      if (payload.kind !== 'thread' || !box) return;
      void actions().then((a) => a.dropOnBox(payload.thread, box));
    },
  });
}

/** The Inbox's Updates row (`updates`), or the Updates view's way back to the Inbox (`inbox`). */
export function useChipDrop(chip: ChipFilter): DropTargetProps {
  return useDropTarget({
    id: `chip:${chip}`,
    verdict: (payload) => (payload.kind === 'thread' ? chipDrop(payload.thread, chip) : null),
    onDrop: (payload) => {
      if (payload.kind !== 'thread' || chipDrop(payload.thread, chip).refused) return;
      void actions().then((a) => a.dropOnChip(payload.thread, chip));
    },
  });
}
