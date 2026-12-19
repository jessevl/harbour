/**
 * @file emptyDraft.ts
 * @description Whether a new mail was left empty: no recipient (To, Cc or Bcc), no subject and nothing written. The body is compared with what the draft opened with, since the server puts the account's signature in a fresh draft. Closing the compose window on an empty new mail discards it at the server instead of leaving it in Drafts.
 * Used by: the compose window.
 */
import type { Draft } from '@/api/composeTypes';

const plain = (text: string): string => text.replace(/\s+/g, ' ').trim();

/** True for a new mail (not a reply or forward) with nothing added to what the server made. */
export function isEmptyNewDraft(draft: Draft, openedWith: string): boolean {
  return draft.kind === 'new' && draft.to.length === 0 && draft.cc.length === 0 && draft.bcc.length === 0 && draft.subject.trim() === '' && plain(draft.body.text) === plain(openedWith);
}
