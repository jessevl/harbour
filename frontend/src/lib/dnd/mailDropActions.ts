/**
 * @file mailDropActions.ts
 * @description What a mail drop does once it lands: move, archive, show under a chip or move to the Home mailbox, for one thread or for the whole selection when the dragged thread is one of several selected. It is its own chunk (loaded on the drop) so the rail, which is in every screen's entry, carries the drop targets without the mail store and its API.
 * Used by: useMailDrops (a dynamic import, on drop).
 */
import { toastSuccessWithAction } from '@frameer/components';
import type { ChipFilter } from '@/api/mailTypes';
import { chipWhere } from '@/lib/mailSelect';
import { applyBulk, BULK_WORDS, bulkMove, draggedSelection } from '@/stores/mailBulk';
import { useMailStore, type MoveTarget } from '@/stores/mailStore';
import type { BoxDrop } from './dropRules';
import type { DraggedThread } from './payload';

/** A thread dropped on a folder row. */
export async function dropOnFolder(thread: DraggedThread, move: MoveTarget): Promise<void> {
  const many = draggedSelection(thread.id);
  if (many) {
    const { change, where } = bulkMove(move);
    await applyBulk(many, change, { success: BULK_WORDS.move(where), verb: 'moved' });
  } else await useMailStore.getState().move(thread.id, move);
}

/** A thread dropped on the Home mailbox's row. */
export async function dropOnHome(thread: DraggedThread): Promise<void> {
  const many = draggedSelection(thread.id);
  if (many) await applyBulk(many, { action: 'home' }, { success: BULK_WORDS.home, verb: 'moved to the Home mailbox' });
  else await useMailStore.getState().moveHome(thread.id);
}

/** A thread dropped on Inbox, Archive, Spam or Trash under All accounts. */
export async function dropOnBox(thread: DraggedThread, box: BoxDrop): Promise<void> {
  const many = draggedSelection(thread.id);
  if (many) {
    if (box === 'archive') await applyBulk(many, { action: 'archive' }, { success: BULK_WORDS.archive, verb: 'archived' });
    else {
      const { change, where } = bulkMove(box === 'inbox' ? { to: 'inbox' } : { to: box });
      await applyBulk(many, change, { success: BULK_WORDS.move(where), verb: 'moved' });
    }
    return;
  }
  const store = useMailStore.getState();
  if (box === 'archive') await store.archive(thread.id);
  else if (box === 'inbox') await store.move(thread.id, { to: 'inbox' });
  else await store.move(thread.id, { to: box });
}

/** A thread dropped on the Updates row or on the Updates view's way back to the Inbox; the toast offers "Always for this sender". */
export async function dropOnChip(thread: DraggedThread, chip: ChipFilter): Promise<void> {
  const id = thread.id;
  const many = draggedSelection(id);
  if (many) {
    await applyBulk(many, { action: 'chip', chip }, { verb: 'moved' });
    return;
  }
  if (!(await useMailStore.getState().moveChip(id, chip, false))) return;
  toastSuccessWithAction(`Shown ${chipWhere(chip)}`, { label: 'Always for this sender', onClick: () => void useMailStore.getState().moveChip(id, chip, true) });
}
