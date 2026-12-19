/**
 * @file swLogic.ts
 * @description The decisions of the service worker as pure functions, so they are tested without a worker: which requests it never touches, which get the app shell, how a push payload becomes a notification, and where a click goes.
 *
 * The push payload is the contract with the server: `{title, body, url, tag, kind, actions?}`, at most 3 KiB, written by `internal/push` and read here.
 * Used by: sw.ts.
 */

/** Paths the worker never answers: the API, DAV, discovery, and the PocketBase admin go to the network untouched. */
const DENY_PREFIXES = ['/api/', '/dav/', '/.well-known/', '/_/'] as const;
/** Files the worker never answers: the worker itself and the manifest (always fresh from the server). */
const DENY_FILES: readonly string[] = ['/sw.js', '/dev-sw.js', '/manifest.webmanifest'];

/** True for a same-origin path the worker must leave alone. */
export function isDenied(pathname: string): boolean {
  if (DENY_FILES.includes(pathname)) return true;
  // `/api` and `/dav` themselves count too, not only what is below them.
  return DENY_PREFIXES.some((prefix) => pathname.startsWith(prefix) || pathname === prefix.slice(0, -1));
}

export type Route = 'ignore' | 'shell' | 'static' | 'dev';

/** What the worker does with a GET request to its own origin. `precached` is false in development, where nothing is precached. */
export function routeFor(pathname: string, mode: string, precached: boolean): Route {
  if (isDenied(pathname)) return 'ignore';
  if (!precached) return 'dev';
  return mode === 'navigate' ? 'shell' : 'static';
}

export type PushKind = 'ask' | 'answer' | 'checkin' | 'away' | 'mail' | 'reminder';

export interface PushAction {
  action: string;
  title: string;
  url: string;
}

export interface PushPayload {
  title: string;
  body: string;
  url: string;
  tag: string;
  kind: PushKind | '';
  actions: PushAction[];
}

const KINDS: readonly string[] = ['ask', 'answer', 'checkin', 'away', 'mail', 'reminder'];
/** A notification shows at most this many buttons (browsers show fewer; the server sends at most 3). */
const MAX_ACTIONS = 3;

const text = (value: unknown): string => (typeof value === 'string' ? value : '');
const asRecord = (value: unknown): Record<string, unknown> => (value && typeof value === 'object' ? (value as Record<string, unknown>) : {});

/** Reads a push message. Anything unreadable still becomes a notification (a push must show one), with a plain title that opens the app. */
export function parsePush(raw: string | null): PushPayload {
  let data: unknown = null;
  if (raw) {
    try {
      data = JSON.parse(raw);
    } catch {
      data = null;
    }
  }
  const record = asRecord(data);
  const actions: PushAction[] = [];
  if (Array.isArray(record.actions)) {
    for (const entry of record.actions.slice(0, MAX_ACTIONS)) {
      const item = asRecord(entry);
      if (text(item.action) && text(item.title)) actions.push({ action: text(item.action), title: text(item.title), url: text(item.url) });
    }
  }
  const kind = text(record.kind);
  return {
    title: text(record.title) || 'Harbour',
    body: text(record.body),
    url: text(record.url) || '/',
    tag: text(record.tag),
    kind: KINDS.includes(kind) ? (kind as PushKind) : '',
    actions,
  };
}

/** The options for `showNotification`. The url and the action urls travel in `data` for the click. */
export function notificationOptions(payload: PushPayload, icon: string): NotificationOptions & { actions?: Array<{ action: string; title: string }> } {
  return {
    body: payload.body,
    icon,
    badge: icon,
    // A tag replaces an earlier notice with the same tag (mail coalesces per account) instead of stacking.
    ...(payload.tag ? { tag: payload.tag } : {}),
    data: { url: payload.url, kind: payload.kind, actions: payload.actions },
    ...(payload.actions.length > 0 ? { actions: payload.actions.map(({ action, title }) => ({ action, title })) } : {}),
  };
}

/**
 * Where a click goes: the chosen action's url, else the notification's. Only addresses on this origin are followed, so a
 * malformed payload cannot send the person elsewhere; anything else opens the app's front page.
 */
export function clickTarget(data: unknown, action: string, origin: string): string {
  const record = asRecord(data);
  let wanted = text(record.url);
  if (action && Array.isArray(record.actions)) {
    const match = record.actions.map(asRecord).find((entry) => entry.action === action);
    if (match && text(match.url)) wanted = text(match.url);
  }
  try {
    const url = new URL(wanted || '/', origin);
    return url.origin === origin ? `${url.pathname}${url.search}${url.hash}` : '/';
  } catch {
    return '/';
  }
}
