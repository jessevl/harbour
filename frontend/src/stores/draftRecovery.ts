/**
 * @file draftRecovery.ts
 * @description Finding the text a closed page left on the device. At start, each draft with a kept state (sync/mail/deviceDrafts) is looked up at the server: one the server no longer has is forgotten, one the server already holds in full is forgotten, and the first one with text the server has not got is handed to `open`, which opens it in the compose window (the compose page on a phone). Opening runs the ordinary restore (composeSave), so the text is saved to the server and, where the server's draft changed meanwhile, merged field by field with the usual notice. A draft always has an id (the server makes it before it opens), so there is no unnamed draft to find; one that is not recovered now (one window at a time) is offered at the next start or when it is opened from Drafts. A server that does not answer leaves everything as it is.
 * Used by: the compose window mount (features/mail/ComposeWindow).
 */
import { getDraft } from '@/api/composeApi';
import { responseStatus } from '@/api/calendarApi';
import { DRAFT_FIELDS, sameField } from '@/lib/draftMerge';
import { dropLocalDraft, loadLocalDraft, localDraftIds } from '@/sync/mail/deviceDrafts';

/** Opens the first draft that holds text the server has not got; returns its id, or null when there is none. */
export async function recoverDrafts(open: (draft: string) => void): Promise<string | null> {
  for (const id of await localDraftIds()) {
    const local = await loadLocalDraft(id);
    if (!local) {
      await dropLocalDraft(id);
      continue;
    }
    try {
      const server = await getDraft(id);
      if (DRAFT_FIELDS.every((key) => sameField(local.fields[key], server[key]))) await dropLocalDraft(id);
      else {
        open(id);
        return id;
      }
    } catch (error) {
      if (responseStatus(error) === 404) await dropLocalDraft(id);
    }
  }
  return null;
}
