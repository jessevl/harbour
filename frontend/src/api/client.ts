/**
 * @file client.ts
 * @description The PocketBase client: one instance for the app, signed-in state kept under the storage key `harbour-auth`, and the 401 notification the session-expired prompt listens to.
 *
 * Components never call PocketBase directly; they go through the files in this folder (AGENTS.md).
 * Used by: the other files of src/api, through `@/api`.
 */
import PocketBase, { BaseAuthStore, ClientResponseError } from 'pocketbase';
import { createKeepSignedInStore } from '@frameer/auth';

/** localStorage key of the signed-in person's token and record. */
const AUTH_STORAGE_KEY = 'harbour-auth';

/**
 * The server is on the same origin in production, and in development behind the Vite proxy, so phones and other
 * machines on the network reach it by the address they used for the app.
 */
function backendUrl(): string {
  return typeof window === 'undefined' ? '' : window.location.origin;
}

const authStore = createKeepSignedInStore(BaseAuthStore, AUTH_STORAGE_KEY);
export const pb = new PocketBase(backendUrl(), authStore);
// SDK 0.29 signs the store out on any 401. Harbour ends a session itself: a 401 opens the session-expired prompt (afterSend below) with the token and the unsent writes kept until the person chooses, and a signed-out store would reload the app past that prompt.
pb.autoClearAuthStore(false);

/** Chooses where the next sign-in is stored: kept across restarts (true), or for this tab's session only (false). Call it before signing in. */
export function setKeepSignedIn(keep: boolean): void {
  authStore.setKeepSignedIn(keep);
}

// Requests that overlap (a listing and its prefetch) must not cancel each other.
pb.autoCancellation(false);

type AuthErrorListener = () => void;
const authErrorListeners = new Set<AuthErrorListener>();

/** Subscribes to 401 responses; used to offer a reconnect when the session ended while the app was open. Returns the unsubscribe function. */
export function onAuthError(listener: AuthErrorListener): () => void {
  authErrorListeners.add(listener);
  return () => {
    authErrorListeners.delete(listener);
  };
}

type RequestFailureListener = () => void;
const requestFailureListeners = new Set<RequestFailureListener>();

/** Subscribes to requests that could not reach the server (a network error) or got 502, 503 or 504 from whatever sits in front of it. The connection watcher checks the server's health at once. Returns the unsubscribe function. */
export function onRequestFailure(listener: RequestFailureListener): () => void {
  requestFailureListeners.add(listener);
  return () => {
    requestFailureListeners.delete(listener);
  };
}

function reportRequestFailure(): void {
  requestFailureListeners.forEach((listener) => listener());
}

/** True for the statuses a proxy or a stopped container answers with when Harbour itself does not. */
function isGatewayStatus(status: number): boolean {
  return status === 502 || status === 503 || status === 504;
}

// The one hook point for every API call: a fetch that reports a network-level failure, set on each request.
pb.beforeSend = (url, options) => {
  const send = options.fetch ?? ((input: RequestInfo | URL, init?: RequestInit) => fetch(input, init));
  return {
    url,
    options: {
      ...options,
      fetch: (input: RequestInfo | URL, init?: RequestInit) =>
        send(input, init).catch((error: unknown) => {
          // An aborted request (a cancelled listing) says nothing about the server.
          if (!(error instanceof DOMException && error.name === 'AbortError')) reportRequestFailure();
          throw error;
        }),
    },
  };
};

// Only 401 means the session ended. 403 is a permission problem and 400 a validation error. 502, 503 and 504 mean the server is not answering.
pb.afterSend = (response, data) => {
  if (response.status === 401) {
    authErrorListeners.forEach((listener) => listener());
  }
  if (isGatewayStatus(response.status)) reportRequestFailure();
  return data;
};

/** True when a signed-in person's token is present and not expired (checked locally). */
export function isAuthenticated(): boolean {
  return pb.authStore.isValid;
}

/** Subscribes to sign-in and sign-out, in this tab and in others. The callback gets whether a valid session exists and whose it is (null when none). Returns the unsubscribe function. */
export function onAuthChange(callback: (isValid: boolean, personId: string | null) => void): () => void {
  return pb.authStore.onChange(() => callback(pb.authStore.isValid, pb.authStore.record?.id ?? null));
}

/** True for the server's 404, which the invitation lookup uses for a link that is unknown, used or expired. */
export function isNotFoundError(error: unknown): boolean {
  return error instanceof ClientResponseError && error.status === 404;
}
