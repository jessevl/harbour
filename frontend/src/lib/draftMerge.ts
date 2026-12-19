/**
 * @file draftMerge.ts
 * @description Two people on one draft (a Home mailbox draft open on two devices, compose.md "Two people on one draft"): a save from an old version is answered with the server's draft, and this merges it with the person's own, field by field, against the version both started from. A field only one side changed takes that side; a field both changed keeps the server's (the other person's words stay; this device's are kept aside for the conflict notice to give back). Also the notice's words. Nothing here talks to the server.
 * Used by: the compose store and the conflict notice.
 */
import type { Draft } from '@/api/composeTypes';

/** The fields a person edits; attachments are changed one by one at the server and are not merged. */
export type DraftFields = Pick<Draft, 'account' | 'from' | 'to' | 'cc' | 'bcc' | 'subject' | 'body'>;
export type DraftField = keyof DraftFields;

export const DRAFT_FIELDS: readonly DraftField[] = ['account', 'from', 'to', 'cc', 'bcc', 'subject', 'body'];

/**
 * The version both sides started from, twice: as the server wrote it (`server`, which compares with the server's answers) and as this device holds it (`local`, which compares with this device's edits). They differ only where the server rewrote what it was sent (it reduces the body to the compose set), so each side is compared with its own kind.
 */
export interface MergeBase {
  server: DraftFields;
  local: DraftFields;
}

export interface MergeResult {
  /** What this device now shows and saves. */
  fields: DraftFields;
  /** Fields taken from the server: the screen shows them anew (the editor opens the body again). */
  taken: DraftField[];
  /** Fields both sides changed in different ways: the server's are kept, this device's are in `mine`. */
  conflicts: DraftField[];
  mine: Partial<DraftFields>;
  /** The base for the next merge: the server's draft is now the version this device works from. */
  base: MergeBase;
}

export function fieldsOf(d: DraftFields): DraftFields {
  return { account: d.account, from: d.from, to: d.to, cc: d.cc, bcc: d.bcc, subject: d.subject, body: d.body };
}

const plain = (text: string): string => text.replace(/\s+/g, ' ').trim();

type FieldValue = DraftFields[DraftField];

const isBody = (v: FieldValue): v is DraftFields['body'] => typeof v === 'object' && !Array.isArray(v);

/** Whether two values of a field say the same. A body is the same when its HTML is, or when its words are (the server's reduction may write the same words with other markup). */
export function sameField(a: FieldValue, b: FieldValue): boolean {
  if (isBody(a) && isBody(b)) return a.html === b.html || plain(a.text) === plain(b.text);
  return JSON.stringify(a) === JSON.stringify(b);
}

function put<K extends DraftField>(into: Partial<DraftFields>, key: K, from: DraftFields): void {
  into[key] = from[key];
}

/** Merges this device's fields with the server's newer draft, field by field, against the base both started from. */
export function mergeDraft(base: MergeBase, local: DraftFields, server: DraftFields): MergeResult {
  const fields: DraftFields = { ...local };
  const nextLocal: DraftFields = { ...base.local };
  const taken: DraftField[] = [];
  const conflicts: DraftField[] = [];
  const mine: Partial<DraftFields> = {};
  for (const key of DRAFT_FIELDS) {
    const theirsChanged = !sameField(server[key], base.server[key]);
    if (!theirsChanged) continue;
    const mineChanged = !sameField(local[key], base.local[key]);
    if (mineChanged && !sameField(local[key], server[key])) {
      conflicts.push(key);
      put(mine, key, local);
    }
    put(fields, key, server);
    put(nextLocal, key, server);
    taken.push(key);
  }
  return { fields, taken, conflicts, mine, base: { server: fieldsOf(server), local: nextLocal } };
}

const FIELD_WORDS: Record<DraftField, string> = { body: 'the text', subject: 'the subject', to: 'the recipients', cc: 'the recipients', bcc: 'the recipients', account: 'From', from: 'From' };

/** "the text and the subject": what both changed, in words, each once. */
export function conflictWhat(fields: readonly DraftField[]): string {
  const words = DRAFT_FIELDS.filter((f) => fields.includes(f))
    .map((f) => FIELD_WORDS[f])
    .filter((w, i, all) => all.indexOf(w) === i);
  if (words.length <= 1) return words.join('');
  return `${words.slice(0, -1).join(', ')} and ${words[words.length - 1] ?? ''}`;
}

/** The notice's sentence. `who` is the other person's name, or empty when it was the person on another device. */
export function conflictWords(fields: readonly DraftField[], who: string, showing: 'theirs' | 'mine'): string {
  const what = conflictWhat(fields);
  if (showing === 'mine') return who ? `Your version of ${what} is shown; it replaces ${who}’s when it saves.` : `Your version of ${what} is shown; it replaces the other one when it saves.`;
  return who ? `${who} changed ${what} of this draft at the same time, so ${who}’s version is shown.` : `You changed ${what} of this draft on another device at the same time, so that version is shown.`;
}
