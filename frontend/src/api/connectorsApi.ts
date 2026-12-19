/**
 * @file connectorsApi.ts
 * @description The typed client of docs/api/connectors.md: the connectors (list, show, change, check now, move, disconnect, history), the admin's client IDs, the sign-ins (Microsoft's device code, Google's browser sign-in, iCloud and other CalDAV servers with a password, an ICS link) and the flows that follow them, the buoy's source list, and the realtime topics `connectors`, `sources` and `connect/<flow>`. Every answer is read without casts; a field of the wrong type falls back to its empty value.
 * Used by: the connectors store, the sources hook and the connector screens.
 */
import { pb } from './client';
import type {
  Access,
  AppSettings,
  AppsChange,
  Connector,
  ConnectorCollection,
  ConnectorPatch,
  Feed,
  FeedFor,
  Flow,
  HistoryEntry,
  Provider,
  Purpose,
  Revoke,
  Source,
} from './connectorsTypes';
import type { Hue } from './types';
import { subscribeTopics } from './familyApi';
import { isRecord, str } from './parse';

const PROVIDERS: readonly Provider[] = ['microsoft', 'google', 'icloud', 'caldav', 'ics'];
const STATES = ['connecting', 'ok', 'syncing', 'failing', 'revoked', 'disconnected'] as const;
const FLOW_STATES = ['pending', 'done', 'expired', 'denied', 'failed'] as const;

function num(value: unknown): number {
  return typeof value === 'number' ? value : 0;
}

function pick<T extends string>(options: readonly T[], value: unknown, fallback: T): T {
  return options.find((option) => option === value) ?? fallback;
}

function access(value: unknown): Access {
  return pick(['write', 'read', 'none'], value, 'none');
}

function parseCollection(data: unknown): ConnectorCollection {
  const d = isRecord(data) ? data : {};
  return {
    id: str(d.id),
    kind: d.kind === 'addressbook' ? 'addressbook' : 'calendar',
    name: str(d.name),
    remoteName: str(d.remoteName),
    selected: d.selected === true,
    reachable: d.reachable !== false,
    gone: d.gone === true,
    count: num(d.count),
  };
}

function parseFeed(data: unknown): Feed | null {
  if (!isRecord(data)) return null;
  return {
    display: str(data.display),
    every: str(data.every, '30m'),
    during: pick(['always', 'workdays'], data.during, 'always'),
    suggestedEvery: typeof data.suggestedEvery === 'string' && data.suggestedEvery !== '' ? data.suggestedEvery : null,
    lastCheckedAt: str(data.lastCheckedAt),
    lastChangedAt: str(data.lastChangedAt),
    details: data.details === 'busy' ? 'busy' : 'all',
    lastStatus: num(data.lastStatus),
    for: data.for === 'family' ? 'family' : 'me',
    work: data.work !== false,
  };
}

/** "me" or "family" for an ICS feed (the short form says it as `for`, the full one in `feed`), else empty. */
function feedForOf(d: Record<string, unknown>): FeedFor | '' {
  const word = isRecord(d.feed) ? d.feed.for : d.for;
  return word === 'family' ? 'family' : word === 'me' ? 'me' : '';
}

export function parseConnector(data: unknown): Connector {
  const d = isRecord(data) ? data : {};
  const permissions = isRecord(d.permissions) ? d.permissions : {};
  const schedule = isRecord(d.schedule) ? d.schedule : {};
  const moving = isRecord(d.moving) ? { job: str(d.moving.job), done: num(d.moving.done), total: num(d.moving.total) } : null;
  return {
    id: str(d.id),
    user: str(d.user),
    provider: pick(PROVIDERS, d.provider, 'ics'),
    label: str(d.label),
    state: pick(STATES, d.state, 'ok'),
    stateWords: str(d.stateWords),
    permissions: { calendar: access(permissions.calendar), contacts: access(permissions.contacts), mail: permissions.mail === true },
    full: 'copyMode' in d,
    account: str(d.account),
    since: str(d.since),
    lastSyncAt: str(d.lastSyncAt),
    lastChangeAt: str(d.lastChangeAt),
    copyMode: d.copyMode === 'live' ? 'live' : 'copy',
    newEventsTo: d.newEventsTo === 'account' ? 'account' : 'family',
    familyLevel: pick(['busy', 'titles', 'everything'], d.familyLevel, 'titles'),
    schedule: { every: str(schedule.every, '30m'), during: pick(['always', 'workdays'], schedule.during, 'always') },
    collections: Array.isArray(d.collections) ? d.collections.map(parseCollection) : [],
    mailAccount: str(d.mailAccount),
    moving,
    feed: parseFeed(d.feed),
    feedFor: feedForOf(d),
  };
}

export function parseFlow(data: unknown): Flow {
  const d = isRecord(data) ? data : {};
  return {
    id: str(d.id),
    provider: pick(PROVIDERS, d.provider, 'microsoft'),
    state: pick(FLOW_STATES, d.state, 'pending'),
    userCode: str(d.userCode),
    verificationUri: str(d.verificationUri),
    expiresAt: str(d.expiresAt),
    connector: typeof d.connector === 'string' && d.connector !== '' ? d.connector : null,
    error: str(d.error),
    authorizeUrl: str(d.authorizeUrl),
  };
}

function parseHistory(data: unknown): HistoryEntry {
  const d = isRecord(data) ? data : {};
  const changes = isRecord(d.changes) ? d.changes : {};
  return {
    at: str(d.at),
    result: pick(['unchanged', 'changed', 'failed'], d.result, 'unchanged'),
    status: num(d.status),
    changes: { added: num(changes.added), changed: num(changes.changed), removed: num(changes.removed) },
    error: str(d.error),
    note: str(d.note),
  };
}

function parseApp(data: unknown): { clientId: string; set: boolean } {
  const d = isRecord(data) ? data : {};
  return { clientId: str(d.clientId), set: d.set === true };
}

function parseApps(data: unknown): AppSettings {
  const d = isRecord(data) ? data : {};
  return { returnUrl: str(d.returnUrl), microsoft: parseApp(d.microsoft), google: parseApp(d.google) };
}

export function parseSource(data: unknown): Source {
  const d = isRecord(data) ? data : {};
  return {
    id: str(d.id),
    kind: d.kind === 'mail' ? 'mail' : 'connector',
    label: str(d.label),
    state: str(d.state),
    words: str(d.words),
    since: str(d.since),
    action: d.action === 'reconnect' || d.action === 'open' ? d.action : null,
  };
}

function list(data: unknown): unknown[] {
  if (Array.isArray(data)) return data;
  if (isRecord(data) && Array.isArray(data.items)) return data.items;
  return [];
}

export async function listConnectors(): Promise<Connector[]> {
  return list(await pb.send('/api/connectors', { method: 'GET' })).map(parseConnector);
}

export async function patchConnector(id: string, change: ConnectorPatch): Promise<Connector> {
  return parseConnector(await pb.send(`/api/connectors/${encodeURIComponent(id)}`, { method: 'PATCH', body: change }));
}

export async function syncConnector(id: string): Promise<void> {
  await pb.send(`/api/connectors/${encodeURIComponent(id)}/sync`, { method: 'POST' });
}

export async function moveConnector(id: string, kinds: { calendar: boolean; contacts: boolean }): Promise<void> {
  await pb.send(`/api/connectors/${encodeURIComponent(id)}/move`, { method: 'POST', body: kinds });
}

/** Disconnects; `keep` leaves the copies in Harbour as local collections. Answers where the person finishes at the provider. */
export async function disconnectConnector(id: string, keep: boolean): Promise<Revoke> {
  const answer: unknown = await pb.send(`/api/connectors/${encodeURIComponent(id)}`, { method: 'DELETE', body: { keep } });
  const data = isRecord(answer) && isRecord(answer.data) ? answer.data : {};
  return pick<Revoke>(['at-provider', 'forget-only', 'not-needed'], data.revoke, 'not-needed');
}

export async function getHistory(id: string): Promise<HistoryEntry[]> {
  return list(await pb.send(`/api/connectors/${encodeURIComponent(id)}/history`, { method: 'GET' })).map(parseHistory);
}

export async function getApps(): Promise<AppSettings> {
  return parseApps(await pb.send('/api/connectors/apps', { method: 'GET' }));
}

export async function putApps(change: AppsChange): Promise<AppSettings> {
  return parseApps(await pb.send('/api/connectors/apps', { method: 'PUT', body: change }));
}

export async function startMicrosoft(purpose: Purpose): Promise<Flow> {
  return parseFlow(await pb.send('/api/connect/microsoft', { method: 'POST', body: purpose }));
}

export async function startGoogle(purpose: Purpose): Promise<Flow> {
  return parseFlow(await pb.send('/api/connect/google', { method: 'POST', body: purpose }));
}

export async function getFlow(id: string): Promise<Flow> {
  return parseFlow(await pb.send(`/api/connect/flows/${encodeURIComponent(id)}`, { method: 'GET' }));
}

export async function stopFlow(id: string): Promise<void> {
  await pb.send(`/api/connect/flows/${encodeURIComponent(id)}`, { method: 'DELETE' });
}

export interface PasswordSignIn {
  email: string;
  password: string;
  server?: string;
}

/** Signs in to iCloud (`password` is the app-specific password) or to another CalDAV server; answers the connector and what part of the purpose failed ('', 'mail' or 'move'). */
export async function connectWithPassword(provider: 'icloud' | 'caldav', input: PasswordSignIn, purpose: Purpose): Promise<{ connector: Connector; error: string }> {
  const body =
    provider === 'icloud'
      ? { email: input.email, appPassword: input.password, ...purpose }
      : { email: input.email, password: input.password, ...(input.server ? { server: input.server } : {}), ...purpose };
  const answer: unknown = await pb.send(`/api/connect/${provider}`, { method: 'POST', body });
  return { connector: parseConnector(answer), error: isRecord(answer) ? str(answer.error) : '' };
}

export interface FeedInput {
  url: string;
  name?: string;
  schedule?: { every: string; during: string };
  for: 'me' | 'family';
  /** False for a calendar from a link that is not a work calendar. */
  work?: boolean;
  hue?: Hue;
}

/** Adds an ICS link; a `202` (a slow first download) answers only the new connector's id. */
export async function connectFeed(input: FeedInput): Promise<{ connector: Connector | null; id: string }> {
  const answer: unknown = await pb.send('/api/connect/ics', { method: 'POST', body: input });
  if (isRecord(answer) && 'provider' in answer) {
    const connector = parseConnector(answer);
    return { connector, id: connector.id };
  }
  return { connector: null, id: isRecord(answer) ? str(answer.id) : '' };
}

export async function getSources(): Promise<Source[]> {
  const answer: unknown = await pb.send('/api/sources/status', { method: 'GET' });
  return isRecord(answer) && Array.isArray(answer.sources) ? answer.sources.map(parseSource) : [];
}

/** Calls `onChange` when a connector of the household changes (a state, a move's progress). */
export function subscribeConnectors(onChange: () => void, onSubscribed?: () => void): () => void {
  return subscribeTopics(['connectors'], onChange, onSubscribed);
}

/** Calls `onChange` when the caller's source list changed (the buoy's words). */
export function subscribeSources(onChange: () => void, onSubscribed?: () => void): () => void {
  return subscribeTopics(['sources'], onChange, onSubscribed);
}

/** Calls `onChange` when a sign-in flow moves. */
export function subscribeFlow(id: string, onChange: () => void): () => void {
  return subscribeTopics([`connect/${id}`], onChange);
}
