/**
 * @file utils.ts
 * @description Error classification for the queue: a network failure or rate limit pauses it, a session that ended (401) pauses it until the same person signs in again, a rejection retrying cannot fix drops the operation, and a missing record is told apart so the queue can move on.
 *
 * Used by: the queue processor, the care and mail queues, and the mail stores.
 */

export function statusOf(err: unknown): number | null {
  if (!err || typeof err !== 'object' || !('status' in err)) return null;
  const status = (err as { status: unknown }).status;
  return typeof status === 'number' ? status : null;
}

/** A readable message for an error of any shape. */
export function describeError(err: unknown): string {
  if (err instanceof Error) return err.message;
  if (typeof err === 'object' && err !== null && 'message' in err && typeof err.message === 'string') return err.message;
  return String(err);
}

/** A network failure (status 0, "Failed to fetch") or a rate limit (429): the operation is fine, the connection is not. */
export function isNetworkError(err: unknown): boolean {
  if (!err) return false;
  const status = statusOf(err);
  if (status === 0 || status === 429) return true;
  const message = String(err).toLowerCase();
  return message.includes('failed to fetch') || message.includes('network error') || message.includes('status 0') || message.includes('too many requests');
}

/** The session ended (401: a password change, Sign out everywhere, an aged token). The write is fine; it waits for the same person to sign in again. */
export function isSessionEnded(err: unknown): boolean {
  return statusOf(err) === 401;
}

/** A failure that keeps a write on the device instead of refusing it: no connection, a rate limit, or a session that ended. */
export function isKeptFailure(err: unknown): boolean {
  return isNetworkError(err) || isSessionEnded(err);
}

/** A rejection retrying cannot fix: a 4xx other than a missing record, a rate limit or an ended session. The queue drops it and refetches. */
export function isPermanentError(err: unknown): boolean {
  const status = statusOf(err);
  return status !== null && status >= 400 && status < 500 && status !== 401 && status !== 404 && status !== 429;
}
