/**
 * @file sessionsApi.ts
 * @description The typed client of docs/api/household.md, "Signed-in browsers": the signed-in person's sessions (one per browser sign-in), Sign out for one of them, and the end of this browser's session at sign-out. Every answer is parsed without casts.
 * Used by: Settings, Security, and the auth store (sign-out).
 */
import { pb } from './client';
import { isRecord, str } from './parse';

export interface BrowserSession {
  id: string;
  /** The browser's User-Agent at sign-in; the page reads the browser and system from it. */
  userAgent: string;
  /** The address it was last seen from, as the server saw it (behind a proxy, the address the proxy passed on). */
  ip: string;
  /** ISO times. */
  signedInAt: string;
  lastSeenAt: string;
  /** This browser. */
  current: boolean;
}

/** PocketBase writes "2026-11-12 09:00:00.000Z"; the browser wants the T. */
function iso(value: unknown): string {
  return str(value).replace(' ', 'T');
}

function parseSession(data: unknown): BrowserSession {
  const d = isRecord(data) ? data : {};
  return { id: str(d.id), userAgent: str(d.userAgent), ip: str(d.ip), signedInAt: iso(d.signedInAt), lastSeenAt: iso(d.lastSeenAt), current: d.current === true };
}

export async function getSessions(): Promise<BrowserSession[]> {
  const data: unknown = await pb.send('/api/account/sessions', { method: 'GET' });
  const list: unknown[] = isRecord(data) && Array.isArray(data.sessions) ? data.sessions : [];
  return list.map(parseSession).filter((s) => s.id !== '');
}

/** Signs one browser out: its token stops working at once. */
export async function endSession(id: string): Promise<void> {
  await pb.send(`/api/account/sessions/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

/** Ends this browser's session at the server, at sign-out; never rejects (the local sign-out goes on whatever the server says). */
export async function endThisSession(): Promise<void> {
  try {
    await pb.send('/api/account/sign-out', { method: 'POST' });
  } catch {
    // offline or already ended: the token is dropped on this device anyway and the session is pruned once it is old
  }
}
