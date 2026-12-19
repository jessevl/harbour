/**
 * @file deleteQuestion.tsx
 * @description Deleting an event, the same from the menu, the swipe (through the menu) and the event panel. An event can be undone, so a delete happens at once with a toast that names what went ("Deleted Football", "Deleted Football, this one only", "Deleted Football from this one on") and Undo, which queues the restore behind the delete (queueRestore). The one question left is for an event with guests deleted whole, in Frameer's confirm dialog (mounted once in the root layout): "Delete Football?" asks whether to tell the guests, with "Delete without telling" as a second way under it, because a cancellation by mail cannot be taken back. Undo after the guests were told brings the event back and says they were told it was cancelled; nobody is invited again by itself.
 * Used by: useEventMenus and the event panel.
 */
import { toastInfo, toastSuccess } from '@frameer/components';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import type { Instance } from '@/api/davTypes';
import { queueDelete, queueRestore } from '@/sync/dav/operations';
import { QUIET } from '@/ui/care/careClasses';
import type { DeleteScope } from './eventMenu';

type Deletable = Pick<Instance, 'object' | 'summary' | 'recurrenceId'>;

/** What the toast says went. */
export function deletedWords(summary: string, scope: DeleteScope): string {
  if (scope === 'occurrence') return `Deleted ${summary}, this one only`;
  if (scope === 'following') return `Deleted ${summary} from this one on`;
  return `Deleted ${summary}`;
}

/** What Undo says once the event is back, when its guests were told it was cancelled. */
export function backWords(summary: string, told: number): string {
  return `${summary} is back. ${told === 1 ? 'The guest was' : `The ${told} guests were`} told it was cancelled; invite them again from the event if it goes ahead.`;
}

/**
 * Queues the delete of `scope` and shows its toast with Undo. `told` is the number of guests the server mails a
 * cancellation (a whole event with guests, not deleted silently).
 */
export async function deleteWithUndo(instance: Deletable, scope: DeleteScope, options: { silent?: boolean; told?: number } = {}): Promise<void> {
  const undo = await queueDelete(instance.object, { ...(options.silent ? { silent: true } : {}), scope, ...(scope !== 'series' && instance.recurrenceId ? { recurrenceId: instance.recurrenceId } : {}) });
  const words = deletedWords(instance.summary, scope);
  if (!undo) {
    toastSuccess(words);
    return;
  }
  const told = options.told ?? 0;
  toastSuccess(words, () => {
    void queueRestore(instance.object, undo);
    if (told > 0) toastInfo(backWords(instance.summary, told));
  });
}

/** Deletes at once with Undo; an event with guests deleted whole asks first whether to tell them. Calls `onDeleted` after the delete is queued. */
export function askDelete(instance: Deletable, scope: DeleteScope, guests: number, onDeleted?: () => void): void {
  const remove = (silent: boolean) => {
    void deleteWithUndo(instance, scope, { silent, told: silent || scope !== 'series' ? 0 : guests });
    onDeleted?.();
  };
  if (!(guests > 0 && scope === 'series')) {
    remove(false);
    return;
  }
  const { requestConfirm, cancel } = useConfirmStore.getState();
  requestConfirm({
    title: `Delete ${instance.summary}?`,
    message: `Tell the ${guests} ${guests === 1 ? 'person' : 'people'} it is cancelled?`,
    confirmLabel: 'Tell them and delete',
    variant: 'danger',
    onConfirm: () => remove(false),
    children: (
      <button
        type="button"
        className={`${QUIET} mt-3`}
        onClick={() => {
          cancel();
          remove(true);
        }}
      >
        Delete without telling
      </button>
    ),
  });
}
