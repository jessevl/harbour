/**
 * @file duplicate.ts
 * @description Duplicate an event: the server copies it (same time and repeat, no guests, no origin mail), the open windows are fetched again, and the copy opens selected in the side panel with an Undo toast that deletes it without keeping it in Recently deleted. The copy is made on the server, not in the offline queue: it needs the stored text of the original.
 * Used by: the event menu (useEventMenus) and the event panel's footer.
 */
import { toastError, toastSuccess } from '@frameer/components';
import { duplicateObject, responseStatus } from '@/api/calendarApi';
import type { Instance } from '@/api/davTypes';
import { useCalendarStore } from '@/stores/calendarStore';
import { useNavigationStore } from '@/stores/navigationStore';
import { queueDelete } from '@/sync/dav/operations';
import { refetchOpenWindows } from '@/sync/dav/windows';

export async function duplicateEvent(instance: Instance): Promise<void> {
  try {
    const { object, instances } = await duplicateObject(instance.object);
    await refetchOpenWindows();
    // The copy's instance at the original's time; a series opens at its first instance still ahead.
    const copy = instances.find((i) => i.start === instance.start) ?? instances[0];
    if (copy) {
      useCalendarStore.getState().select(copy.key);
      useNavigationStore.getState().setSidePanelOpen(true);
    }
    toastSuccess(`Copied ${instance.summary}`, () => void queueDelete(object.id, { scope: 'series', silent: true, keep: false }));
  } catch (error) {
    toastError(responseStatus(error) === 409 ? 'This event cannot be duplicated.' : 'Could not duplicate the event.');
  }
}
