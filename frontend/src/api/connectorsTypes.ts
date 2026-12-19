/**
 * @file connectorsTypes.ts
 * @description The shapes of docs/api/connectors.md: a connector (in full for its owner, in the short form for other adults), its collections, the work feed's `feed`, sign-in flows with their purpose, the check history, the admin's apps and the buoy's source list. Parsing is in connectorsApi.
 * Used by: connectorsApi, the connectors store and the connector screens.
 */

export type Provider = 'microsoft' | 'google' | 'icloud' | 'caldav' | 'ics';
export type ConnectorState = 'connecting' | 'ok' | 'syncing' | 'failing' | 'revoked' | 'disconnected';
export type Access = 'write' | 'read' | 'none';
export type FamilyLevel = 'busy' | 'titles' | 'everything';
export type CopyMode = 'copy' | 'live';
export type NewEventsTo = 'family' | 'account';
export type During = 'always' | 'workdays';

export interface Permissions {
  calendar: Access;
  contacts: Access;
  mail: boolean;
}

export interface ConnectorCollection {
  id: string;
  kind: 'calendar' | 'addressbook';
  name: string;
  remoteName: string;
  selected: boolean;
  reachable: boolean;
  /** The provider no longer lists it; its copy stays, not synced, until the owner removes it. */
  gone: boolean;
  count: number;
}

export interface Schedule {
  every: string;
  during: During;
}

export interface Moving {
  job: string;
  done: number;
  total: number;
}

export type FeedFor = 'me' | 'family';

export interface Feed {
  display: string;
  every: string;
  during: During;
  suggestedEvery: string | null;
  lastCheckedAt: string;
  lastChangedAt: string;
  details: 'all' | 'busy';
  lastStatus: number;
  /** Whose feed it is: one person's or the whole household's. */
  for: FeedFor;
  /** A private work calendar (left out of the family's view), as against a calendar from a link. */
  work: boolean;
}

export interface Connector {
  id: string;
  /** The owner's person id. */
  user: string;
  provider: Provider;
  label: string;
  state: ConnectorState;
  stateWords: string;
  permissions: Permissions;
  /** False for the short form other adults get: only the fields above are filled. */
  full: boolean;
  account: string;
  since: string;
  lastSyncAt: string;
  lastChangeAt: string;
  copyMode: CopyMode;
  newEventsTo: NewEventsTo;
  familyLevel: FamilyLevel;
  schedule: Schedule;
  collections: ConnectorCollection[];
  mailAccount: string;
  moving: Moving | null;
  feed: Feed | null;
  /** Set for an ICS feed, in the short form too: "me" or "family". */
  feedFor?: FeedFor | '';
}

/** What a sign-in sets up (docs/api/connectors.md, Purpose). */
export interface Purpose {
  calendar: boolean;
  contacts: 'keep' | 'move' | 'none';
  mail: boolean;
  returnTo?: string;
}

export type FlowState = 'pending' | 'done' | 'expired' | 'denied' | 'failed';

export interface Flow {
  id: string;
  provider: Provider;
  state: FlowState;
  userCode: string;
  verificationUri: string;
  expiresAt: string;
  connector: string | null;
  /** Empty, or a short code: mail, move, profile, refused, unreadable, stopped, error. */
  error: string;
  /** Google only: where the browser goes to sign in. */
  authorizeUrl: string;
}

export interface HistoryEntry {
  at: string;
  result: 'unchanged' | 'changed' | 'failed';
  status: number;
  changes: { added: number; changed: number; removed: number };
  error: string;
  note: string;
}

export interface AppSettings {
  returnUrl: string;
  microsoft: { clientId: string; set: boolean };
  google: { clientId: string; set: boolean };
}

export interface AppsChange {
  microsoft?: { clientId: string } | null;
  google?: { clientId: string; clientSecret?: string } | null;
}

export type SourceKind = 'connector' | 'mail';

/** One row of GET /api/sources/status: what the buoy shows for a source. */
export interface Source {
  id: string;
  kind: SourceKind;
  label: string;
  state: string;
  words: string;
  since: string;
  action: 'reconnect' | 'open' | null;
}

export type Revoke = 'at-provider' | 'forget-only' | 'not-needed';

/** The changes PATCH /api/connectors/{id} takes; every field is optional. */
export interface ConnectorPatch {
  label?: string;
  permissions?: { calendar?: Access; contacts?: Access };
  copyMode?: CopyMode;
  newEventsTo?: NewEventsTo;
  familyLevel?: FamilyLevel;
  schedule?: Partial<Schedule>;
  collections?: Array<{ id: string; selected: boolean }>;
  url?: string;
}
