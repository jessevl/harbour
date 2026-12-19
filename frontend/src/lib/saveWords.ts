/**
 * @file saveWords.ts
 * @description Where a draft is saved, in words: "Saving…", "Not saved yet · trying again" (a failed save is tried again by itself), "Saved as a draft" once the account's Drafts folder holds it, else "Saved".
 * Used by: the compose page's docked bar and the footer of the compose window and the inline reply.
 */
import type { Draft } from '@/api/composeTypes';
import type { SaveState } from '@/stores/composeSave';

export function saveWords(save: SaveState, draft: Draft): string {
  // Nothing typed yet (a fresh reply or mail the server still counts as untouched): nothing to say about saving.
  if (draft.untouched && save === 'saved') return '';
  if (save === 'saving' || save === 'dirty') return 'Saving…';
  if (save === 'failed') return 'Not saved yet · trying again';
  return draft.providerSavedAt ? 'Saved as a draft' : 'Saved';
}

