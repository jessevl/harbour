/**
 * @file connectors.ts
 * @description Pure helpers of the connector screens: the buoy's errors from the server's source list (words made on the server), a connector's state in words and tone, the purpose a Reconnect asks for, the schedule choices, a check's line in History ("Unchanged · 304"), Move's progress, the person-by-person lookup Settings › Storage needs, and what a refused field of a feed means.
 * Used by: the sources hook, the connector screens and their tests.
 */
import type { Connector, ConnectorCollection, ConnectorState, HistoryEntry, Purpose, Source } from '@/api/connectorsTypes';
import type { SyncError } from '@/stores/syncStore';

/** The sources that make the buoy tilt: a failing or revoked connector, a mail account that failed or needs a sign-in. */
export function sourcesToErrors(sources: readonly Source[]): SyncError[] {
  return sources
    .filter((s) => s.state === 'failing' || s.state === 'revoked' || s.state === 'reconnect')
    .map((s) => ({ id: s.id, source: s.label, message: s.words, action: s.action, kind: s.kind }));
}

/** Where the buoy leads when it is tilted: the page that fixes that kind of source, with a connection opened on its row (Reconnect is there). */
export function errorHref(error: SyncError | undefined): string {
  if (!error) return '/settings/connectors';
  if (error.kind === 'mail') return '/settings/mail-accounts';
  return error.id ? `/settings/connectors?connection=${encodeURIComponent(error.id)}` : '/settings/connectors';
}

/** The calendar connector made last: the one the Done card's family-level question is about (`since` is when it was connected; the later in the list wins a tie). */
export function newestCalendarConnector(connectors: readonly Connector[]): Connector | undefined {
  const stamp = (c: Connector) => (c.since ? Date.parse(c.since) || 0 : 0);
  return connectors.filter((c) => c.permissions.calendar !== 'none').reduce<Connector | undefined>((best, c) => (best === undefined || stamp(c) >= stamp(best) ? c : best), undefined);
}

/** What a new sign-in sets up unless the person changes it: the calendar, with the contacts kept at the provider. */
export const DEFAULT_PURPOSE: Purpose = { calendar: true, contacts: 'keep', mail: false };

/** A purpose with nothing in it is refused by the server; the card says so before asking. */
export function purposeEmpty(purpose: Purpose): boolean {
  return !purpose.calendar && purpose.contacts === 'none' && !purpose.mail;
}

export type Tone = 'good' | 'warn' | 'bad' | 'quiet';

/** The state of a connector in a few words, and how it should look. */
export function stateOf(connector: Pick<Connector, 'state' | 'stateWords' | 'label' | 'moving'>): { words: string; tone: Tone } {
  if (connector.moving) return { words: movingWords(connector.moving), tone: 'quiet' };
  const states: Record<ConnectorState, { words: string; tone: Tone }> = {
    connecting: { words: 'Connecting…', tone: 'quiet' },
    ok: { words: 'Up to date', tone: 'good' },
    syncing: { words: 'Checking…', tone: 'quiet' },
    failing: { words: connector.stateWords || `${connector.label} not reachable`, tone: 'warn' },
    revoked: { words: connector.stateWords || `${connector.label} needs you to sign in again`, tone: 'bad' },
    disconnected: { words: 'Disconnected', tone: 'quiet' },
  };
  return states[connector.state];
}

export function movingWords(moving: { done: number; total: number } | null): string {
  return moving ? `Moving ${moving.done} of ${moving.total}` : '';
}

/** The choices of "Check for changes", in the server's words and the seed's. */
export const EVERY_CHOICES: ReadonlyArray<{ id: string; label: string }> = [
  { id: '5m', label: '5 min' },
  { id: '15m', label: '15 min' },
  { id: '30m', label: '30 min' },
  { id: '1h', label: '1 hour' },
  { id: '3h', label: '3 hours' },
  { id: '1d', label: 'Daily' },
];

export const DURING_CHOICES: ReadonlyArray<{ id: string; label: string }> = [
  { id: 'workdays', label: 'Work days, 07:00 to 19:00' },
  { id: 'always', label: 'Always' },
];

export function everyLabel(value: string): string {
  return EVERY_CHOICES.find((c) => c.id === value)?.label ?? value;
}

/** What a Reconnect asks the provider for: what the connector already does. */
export function purposeOf(connector: Pick<Connector, 'permissions'>): Purpose {
  const { calendar, contacts, mail } = connector.permissions;
  const wantsCalendar = calendar !== 'none';
  const wantsContacts = contacts !== 'none';
  // Never an empty purpose (the server answers 400): a connector with nothing left reconnects its calendar.
  return { calendar: wantsCalendar || (!wantsContacts && !mail), contacts: wantsContacts ? 'keep' : 'none', mail };
}

/** A check in History: "Unchanged · 304", "2 changed · 200", "Failed · could not be reached". */
/** The words beside a kept calendar or book: its count, and whether the provider still lists it or answers. */
export function collectionWords(c: Pick<ConnectorCollection, 'kind' | 'selected' | 'reachable' | 'gone' | 'count'>, label: string): string {
  if (!c.selected) return 'not kept';
  const count = `${c.count} ${c.kind === 'calendar' ? 'events' : 'contacts'}`;
  if (c.gone) return `${count} · no longer at ${label}; untick to remove`;
  return c.reachable ? count : `${count} · not reachable`;
}

export function historyLine(entry: HistoryEntry): string {
  if (entry.result === 'failed') return `Failed · ${errorWords(entry.error)}`;
  if (entry.result === 'unchanged') return entry.status > 0 ? `Unchanged · ${entry.status}` : 'Unchanged';
  const { added, changed, removed } = entry.changes;
  const parts = [added > 0 ? `${added} added` : '', changed > 0 ? `${changed} changed` : '', removed > 0 ? `${removed} removed` : ''].filter(Boolean);
  const words = parts.length > 0 ? parts.join(', ') : 'Changed';
  return entry.status > 0 ? `${words} · ${entry.status}` : words;
}

const ERROR_WORDS: Record<string, string> = {
  unreachable: 'could not be reached',
  revoked: 'sign-in refused',
  'rate-limited': 'asked to slow down',
  'too-large': 'the feed is too large',
  'not-calendar': 'the link is not a calendar',
  'too-many': 'too many events to copy',
  refused: 'the provider refused it',
  incomplete: 'the answer was incomplete; nothing was removed',
  'link-broken': 'the link did not give the calendar',
};

export function errorWords(code: string): string {
  return ERROR_WORDS[code] ?? 'something went wrong';
}

/** The sentence under a finished sign-in whose purpose only partly worked (the flow's `error`). */
export function flowProblem(error: string): string {
  switch (error) {
    case '':
      return '';
    case 'mail':
      return 'Your calendar and contacts are set up, but the mail account could not sign in. Add it under Mail accounts.';
    case 'move':
      return 'Connected, but moving your contacts could not start. Use Move on the connection to try again.';
    case 'profile':
      return 'The provider did not say which account this is. Try signing in again.';
    case 'refused':
      return 'The provider refused the sign-in.';
    case 'stopped':
      return 'The sign-in was stopped.';
    case 'unreadable':
    case 'error':
      return 'The sign-in could not be finished. Try again.';
    default:
      return 'The sign-in could not be finished. Try again.';
  }
}

/** The connectors that belong to a person (their own; other adults' short forms come with `user`). */
export function connectorsOf(connectors: readonly Connector[], person: string): Connector[] {
  return connectors.filter((c) => c.user === person && c.provider !== 'ics');
}

/** The ICS feeds that are a person's work calendars. */
export function workFeedsOf(connectors: readonly Connector[], person: string): Connector[] {
  return connectors.filter((c) => c.user === person && c.provider === 'ics' && c.full && c.feed?.work !== false);
}

/** The calendars from links that are not work calendars: the person's own, and the family's feeds (any adult added them). */
export function calendarFeedsOf(connectors: readonly Connector[], person: string): Connector[] {
  return connectors.filter((c) => c.provider === 'ics' && (c.feedFor === 'family' || (c.user === person && c.full && c.feed?.work === false)));
}

/** "Connected, two-way" or "Connected, read-only" for a kind of data a connector covers; empty when it covers none. */
export function connectedWords(connector: Connector, kind: 'calendar' | 'contacts'): string {
  const access = connector.permissions[kind];
  if (access === 'none') return '';
  return access === 'write' ? 'Connected, two-way' : 'Connected, read-only';
}

/** A person's ISO time as "Today 09:30" or "12 Nov 09:30" (in the browser's zone the page already shows the household in). */
export function whenWords(iso: string, now: Date = new Date()): string {
  if (iso === '') return 'not yet';
  const at = new Date(iso);
  if (Number.isNaN(at.getTime())) return '';
  const time = at.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit', hour12: false });
  const same = (a: Date, b: Date) => a.getFullYear() === b.getFullYear() && a.getMonth() === b.getMonth() && a.getDate() === b.getDate();
  if (same(at, now)) return `Today ${time}`;
  const yesterday = new Date(now.getTime() - 86_400_000);
  if (same(at, yesterday)) return `Yesterday ${time}`;
  return `${at.toLocaleDateString('en-GB', { day: 'numeric', month: 'short' })} ${time}`;
}

/** "Office 365" for the host of an Office 365 link, else the host. */
export function sourceName(display: string): string {
  const host = display.split('/')[0] ?? '';
  return host.includes('office365') || host.includes('outlook') ? 'Office 365' : host;
}

/** What a refused field of a calendar from a link means (POST /api/connect/ics and PATCH /api/connectors/{id} name it). */
export const FEED_FIELDS: Readonly<Record<string, string>> = {
  url: 'Paste a calendar link that starts with https:// or webcal://, has no password in it and is not added yet.',
  name: 'Keep the name under 100 characters.',
};

/** What a refused field of an iCloud or CalDAV sign-in means (POST /api/connect/icloud and /api/connect/caldav name it). */
export const SIGN_IN_FIELDS: Readonly<Record<string, string>> = {
  email: 'Enter the whole address, such as name@example.com.',
  appPassword: 'Paste the app-specific password as Apple shows it: four groups of four letters, such as abcd-efgh-ijkl-mnop.',
  password: 'Enter the password.',
  server: 'Enter the server address with https://, such as https://dav.example.com.',
};
