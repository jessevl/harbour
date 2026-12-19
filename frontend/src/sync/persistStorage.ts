/**
 * @file persistStorage.ts
 * @description Asks the browser to keep this site's storage (`navigator.storage.persist()`): without it Safari outside the Home Screen and Chrome under storage pressure may clear IndexedDB, and with it the queue of changes not sent, the kept calendar and the sealed mail. Chrome and Safari decide without asking the person; Firefox shows a prompt, so the request is made right after a sign-in, and otherwise once per device (for a person who was signed in before Harbour asked). A storage that is already persistent, or a browser without the API, asks nothing.
 * Used by: the auth store.
 */

/** localStorage key that says this device was asked once; it names no person, so sign-out leaves it. */
const ASKED_KEY = 'harbour-storage-persist-asked';

function askedBefore(): boolean {
  try {
    return window.localStorage.getItem(ASKED_KEY) !== null;
  } catch {
    return false;
  }
}

function noteAsked(): void {
  try {
    window.localStorage.setItem(ASKED_KEY, new Date().toISOString());
  } catch {
    // Nowhere to note it: the next start asks again.
  }
}

/**
 * Asks for persistent storage. `afterSignIn` asks even when this device was asked before (a sign-in is the moment a
 * prompt makes sense); otherwise only a device never asked is. Resolves with whether the storage is persistent, or
 * null when nothing was asked; never rejects.
 */
export async function askPersistentStorage(afterSignIn: boolean): Promise<boolean | null> {
  const storage = typeof navigator === 'undefined' ? undefined : navigator.storage;
  if (!storage || typeof storage.persist !== 'function') return null;
  try {
    if (typeof storage.persisted === 'function' && (await storage.persisted())) return true;
    if (!afterSignIn && askedBefore()) return null;
    noteAsked();
    return await storage.persist();
  } catch {
    return null;
  }
}
