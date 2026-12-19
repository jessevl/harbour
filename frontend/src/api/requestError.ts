/**
 * @file requestError.ts
 * @description The words for a request that failed, the same on every screen: what did not work (the caller's fallback, "Could not save the place.") and, where the answer tells, what to do about it. The server's own text is never shown: a field error becomes the form's sentence for that field (`fields`, keyed by the server's field name, "legs" → "Choose the drop-offs or pick-ups to ask for."), or "Check the highlighted field." when the form marks the field itself (`marks`), or else "Check what you entered."; a status becomes a sentence of its own (no connection, signed out, not allowed, gone, too large, too many tries, the server's trouble). The exception is a conflict (409, 412) or a refusal (422): Harbour's handlers write those messages for people by contract (docs/api/README.md: "This e-mail address belongs to someone else.", "Apple did not accept this app-specific password."), and they say what to do better than any guess here, so they are shown as they are. What the server said goes to the console for debugging.
 * Used by: every form and toast that reports a failed request (through `requestErrorMessage`, re-exported by the auth store).
 */
import { ClientResponseError } from 'pocketbase';

/** What a write that cannot be kept on the device says offline (the care writes say the same). */
const OFFLINE = 'Needs a connection';

export interface RequestWords {
  /** The form's sentence for each field it sends, by the server's field name. */
  fields?: Readonly<Record<string, string>>;
  /** The form marks the failed field (`requestFailure().field`): an unknown field says "Check the highlighted field." */
  marks?: boolean;
}

export interface RequestFailure {
  message: string;
  /** The server's name of the first field it refused, for the form to mark. */
  field?: string;
}

const isRecord = (value: unknown): value is Record<string, unknown> => typeof value === 'object' && value !== null && !Array.isArray(value);

/** "Could not save" → "Could not save." so a second sentence can follow. */
function sentence(text: string): string {
  const trimmed = text.trim();
  return /[.!?…]$/.test(trimmed) ? trimmed : `${trimmed}.`;
}

/** The field names a 400 names: Harbour's `data.fields` (name → text) or PocketBase's `data.<name>.message`. */
export function failedFields(data: unknown): string[] {
  if (!isRecord(data)) return [];
  if (isRecord(data.fields)) return Object.keys(data.fields);
  return Object.entries(data)
    .filter(([, detail]) => typeof detail === 'string' || (isRecord(detail) && 'message' in detail))
    .map(([name]) => name);
}

/** The statuses whose message Harbour writes for people (docs/api/README.md). */
const FOR_PEOPLE = new Set([409, 412, 422]);

/** What a status says to do, after what did not work. */
function statusWords(status: number): string | null {
  if (status === 401) return 'You are signed out. Sign in again and try once more.';
  if (status === 403) return 'You may not do this.';
  if (status === 404) return 'It is no longer there; it may have been removed elsewhere.';
  if (status === 409 || status === 412) return 'It changed elsewhere in the meantime. Look again and try once more.';
  if (status === 413) return 'It is too large.';
  if (status === 429) return 'Too many tries. Wait a minute and try again.';
  if (status >= 500) return 'Something went wrong on the server. Try again in a moment.';
  return null;
}

const offline = (): boolean => typeof navigator !== 'undefined' && navigator.onLine === false;

/** The words for a failed request, and the field to mark when the server refused one. */
export function requestFailure(error: unknown, fallback: string, words: RequestWords = {}): RequestFailure {
  const failed = sentence(fallback);
  if (error instanceof ClientResponseError) {
    if (error.isAbort) return { message: failed };
    // The server's text is for whoever debugs this, never for the screen.
    console.warn('[request] failed', error.status, error.url, error.response);
    if (error.status === 0) return { message: `${failed} ${offline() ? `${OFFLINE}.` : 'Harbour could not be reached. Check the connection and try again.'}` };
    if (FOR_PEOPLE.has(error.status) && typeof error.response.message === 'string' && error.response.message.trim() !== '') return { message: error.response.message.trim() };
    if (error.status === 400) {
      const names = failedFields(error.response.data);
      const known = names.find((name) => words.fields?.[name] !== undefined);
      if (known !== undefined) return { message: words.fields?.[known] ?? failed, field: known };
      const first = names[0];
      if (first !== undefined) return { message: `${failed} ${words.marks ? 'Check the highlighted field.' : 'Check what you entered.'}`, field: first };
      return { message: failed };
    }
    const said = statusWords(error.status);
    return { message: said ? `${failed} ${said}` : failed };
  }
  // A plain Error is the app's own (a shape it does not know, a job that failed with the server's words): only the connection's word is for people.
  if (error instanceof Error) {
    if (error.message === OFFLINE || offline()) return { message: `${failed} ${OFFLINE}.` };
    console.warn('[request] failed', error);
  }
  return { message: failed };
}

/** The same words for a failure known only by its status (the sync queue's drop): the server's text only for 409, 412 and 422. */
export function statusFailureMessage(status: number, fallback: string, said = ''): string {
  if (FOR_PEOPLE.has(status) && said.trim() !== '') return said.trim();
  const words = statusWords(status);
  return words ? `${sentence(fallback)} ${words}` : sentence(fallback);
}

/** A readable message from a failed request; see `requestFailure`. */
export function requestErrorMessage(error: unknown, fallback: string, words?: RequestWords): string {
  return requestFailure(error, fallback, words).message;
}
