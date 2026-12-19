/**
 * @file deviceMail.ts
 * @description What this device keeps of mail so it can be read offline: the person's account list, the first page of each box or folder seen, the threads that were opened, and the bodies that were opened. Everything is sealed with AES-GCM under a non-extractable WebCrypto key kept in `meta`, so a copy of the browser's storage holds no readable mail. Bodies are capped (25 MB or 500 bodies, least recently opened dropped first). The provider stays the truth: a copy is only shown when the network cannot answer, a fresh answer always replaces it, and each copy goes when its message is removed (realtime `removed`), when its thread leaves every cached box on a refetch, when the server answers 404 for it, when its account is removed, when the person signs out, or when Settings empties it. Every function swallows storage and crypto failures: a device without WebCrypto (an insecure origin) keeps nothing, and every feature works with the cache empty.
 * Used by: the mail store, the message body, the mail queue and Settings › Mail accounts.
 */
import type { BoxAnswer, MailAccount, MessageBody, ThreadDetail, ThreadRow, UpdatesSummary } from '@/api/mailTypes';
import { getMeta, offlineDb, setMeta } from '../offlineDb';

/** The cap on sealed bodies. */
export const MAX_BODY_BYTES = 25 * 1024 * 1024;
export const MAX_BODIES = 500;
/** Opened threads and seen lists are small next to bodies; they have their own caps. */
export const MAX_THREADS = 200;
export const MAX_BOXES = 16;

const KEY_NAME = 'mailKey';
/** The account list lives in the lists' table under this key. */
const ACCOUNTS_KEY = 'accounts';

export interface BoxSnapshot {
  rows: ThreadRow[];
  next: string;
  /** The Inbox's Updates row. */
  updates?: UpdatesSummary;
}

let keyPromise: Promise<CryptoKey | null> | null = null;

/** The device's sealing key: made once, never extractable, and kept in IndexedDB as a CryptoKey (the browser never shows its bytes). */
function sealingKey(): Promise<CryptoKey | null> {
  keyPromise ??= (async () => {
    const subtle = globalThis.crypto?.subtle;
    if (!subtle) return null;
    const held = await getMeta<CryptoKey>(KEY_NAME);
    if (held) return held;
    const made = await subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, ['encrypt', 'decrypt']);
    await setMeta(KEY_NAME, made);
    return made;
  })().catch(() => {
    keyPromise = null;
    return null;
  });
  return keyPromise;
}

interface Sealed {
  iv: Uint8Array<ArrayBuffer>;
  data: ArrayBuffer;
}

export async function seal(value: unknown): Promise<(Sealed & { bytes: number }) | null> {
  const key = await sealingKey();
  if (!key) return null;
  const plain = new TextEncoder().encode(JSON.stringify(value));
  const iv = globalThis.crypto.getRandomValues(new Uint8Array(12));
  const data = await globalThis.crypto.subtle.encrypt({ name: 'AES-GCM', iv }, key, plain);
  return { iv, data, bytes: plain.byteLength };
}

export async function open<T>(sealed: Sealed): Promise<T | undefined> {
  try {
    const key = await sealingKey();
    if (!key) return undefined;
    const plain = await globalThis.crypto.subtle.decrypt({ name: 'AES-GCM', iv: new Uint8Array(sealed.iv) }, key, new Uint8Array(sealed.data));
    return JSON.parse(new TextDecoder().decode(plain)) as T;
  } catch {
    // A copy sealed under an older key cannot be read: it is as good as absent.
    return undefined;
  }
}

/** Runs a storage step; the copy is a convenience, so a failure only means "not kept". */
async function quietly(work: () => Promise<unknown>): Promise<void> {
  try {
    await work();
  } catch {
    // Nothing kept.
  }
}

// ----- bodies

/** Seals a body the person opened, then drops the least recently opened ones past the cap. */
export function sealBody(message: string, thread: string, account: string, body: MessageBody): Promise<void> {
  return quietly(async () => {
    const sealed = await seal(body);
    if (!sealed || sealed.bytes > MAX_BODY_BYTES) return;
    await offlineDb.mailBodies.put({ id: message, thread, account, bytes: sealed.bytes, openedAt: Date.now(), iv: sealed.iv, data: sealed.data });
    await enforceBodyCap();
  });
}

async function enforceBodyCap(): Promise<void> {
  const all = await offlineDb.mailBodies.orderBy('openedAt').toArray();
  let bytes = all.reduce((sum, r) => sum + r.bytes, 0);
  let count = all.length;
  const drop: string[] = [];
  for (const record of all) {
    if (bytes <= MAX_BODY_BYTES && count <= MAX_BODIES) break;
    drop.push(record.id);
    bytes -= record.bytes;
    count -= 1;
  }
  if (drop.length > 0) await offlineDb.mailBodies.bulkDelete(drop);
}

/** A body held on the device, or undefined. Reading it counts as opening it again. */
export async function openBody(message: string): Promise<MessageBody | undefined> {
  try {
    const record = await offlineDb.mailBodies.get(message);
    if (!record) return undefined;
    const body = await open<MessageBody>(record);
    if (body) await offlineDb.mailBodies.update(message, { openedAt: Date.now() });
    return body;
  } catch {
    return undefined;
  }
}

export function dropBody(message: string): Promise<void> {
  return quietly(() => offlineDb.mailBodies.delete(message));
}

/** What the device holds of bodies, for Settings. */
export async function deviceMailUsage(): Promise<{ bytes: number; bodies: number }> {
  try {
    const all = await offlineDb.mailBodies.toArray();
    return { bytes: all.reduce((sum, r) => sum + r.bytes, 0), bodies: all.length };
  } catch {
    return { bytes: 0, bodies: 0 };
  }
}

// ----- threads

export function saveThread(detail: ThreadDetail): Promise<void> {
  return quietly(async () => {
    const sealed = await seal(detail);
    if (!sealed) return;
    await offlineDb.mailThreads.put({ id: detail.thread.id, account: detail.thread.account, openedAt: Date.now(), iv: sealed.iv, data: sealed.data });
    const count = await offlineDb.mailThreads.count();
    if (count > MAX_THREADS) await offlineDb.mailThreads.bulkDelete(await offlineDb.mailThreads.orderBy('openedAt').limit(count - MAX_THREADS).primaryKeys());
  });
}

export async function loadThread(thread: string): Promise<ThreadDetail | undefined> {
  try {
    const record = await offlineDb.mailThreads.get(thread);
    return record ? await open<ThreadDetail>(record) : undefined;
  } catch {
    return undefined;
  }
}

/** Forgets threads and their bodies (their messages were removed, or the server says they are gone). */
export function dropThreads(threads: readonly string[]): Promise<void> {
  if (threads.length === 0) return Promise.resolve();
  return quietly(async () => {
    await offlineDb.mailThreads.bulkDelete([...threads]);
    await offlineDb.mailBodies.where('thread').anyOf([...threads]).delete();
  });
}

// ----- lists

/**
 * Keeps a list's first page as the server just sent it. A thread that was on the page before and is on no cached page now has left the lists: its copy goes too.
 * `key` is the view's key (`box:inbox:inbox`, `folder:<id>`).
 */
export function saveBox(key: string, snapshot: BoxSnapshot): Promise<void> {
  return quietly(async () => {
    const sealed = await seal(snapshot);
    if (!sealed) return;
    const before = await loadBox(key);
    await offlineDb.mailBoxes.put({ key, version: String(Date.now()), iv: sealed.iv, data: sealed.data });
    const lists = (await offlineDb.mailBoxes.orderBy('version').primaryKeys()).filter((k) => k !== ACCOUNTS_KEY);
    if (lists.length > MAX_BOXES) await offlineDb.mailBoxes.bulkDelete(lists.slice(0, lists.length - MAX_BOXES));
    if (!before) return;
    const now = new Set(snapshot.rows.map((r) => r.id));
    const left = before.rows.map((r) => r.id).filter((id) => !now.has(id));
    if (left.length === 0) return;
    const elsewhere = new Set<string>();
    for (const other of await offlineDb.mailBoxes.toArray()) {
      if (other.key === key || other.key === ACCOUNTS_KEY) continue;
      for (const row of (await open<BoxSnapshot>(other))?.rows ?? []) elsewhere.add(row.id);
    }
    await dropThreads(left.filter((id) => !elsewhere.has(id)));
  });
}

export async function loadBox(key: string): Promise<BoxSnapshot | undefined> {
  try {
    const record = await offlineDb.mailBoxes.get(key);
    return record ? await open<BoxSnapshot>(record) : undefined;
  } catch {
    return undefined;
  }
}

/** A list's cached page as the answer the store expects. */
export async function loadBoxAnswer(key: string): Promise<BoxAnswer | undefined> {
  const snapshot = await loadBox(key);
  if (!snapshot) return undefined;
  return snapshot.updates ? { threads: snapshot.rows, next: snapshot.next, updates: snapshot.updates } : { threads: snapshot.rows, next: snapshot.next };
}

/** Every thread row on the cached lists, each once, newest list first: what the command palette searches before the server answers. */
export async function loadRecentThreads(): Promise<ThreadRow[]> {
  try {
    const seen = new Map<string, ThreadRow>();
    for (const record of await offlineDb.mailBoxes.orderBy('version').reverse().toArray()) {
      if (record.key === ACCOUNTS_KEY) continue;
      for (const row of (await open<BoxSnapshot>(record))?.rows ?? []) if (!seen.has(row.id)) seen.set(row.id, row);
    }
    return [...seen.values()];
  } catch {
    return [];
  }
}

// ----- accounts

/** Keeps the person's account list (the Mail page is empty without it), in the lists' table under its own key. */
export function saveAccounts(accounts: readonly MailAccount[]): Promise<void> {
  return quietly(async () => {
    const sealed = await seal(accounts);
    if (sealed) await offlineDb.mailBoxes.put({ key: ACCOUNTS_KEY, version: String(Date.now()), iv: sealed.iv, data: sealed.data });
  });
}

export async function loadAccounts(): Promise<MailAccount[] | undefined> {
  try {
    const record = await offlineDb.mailBoxes.get(ACCOUNTS_KEY);
    return record ? await open<MailAccount[]>(record) : undefined;
  } catch {
    return undefined;
  }
}

// ----- emptying

/** Forgets the mail of an account that was removed. Lists mix accounts, so they all go. */
export function dropAccount(account: string): Promise<void> {
  return quietly(async () => {
    await offlineDb.mailBoxes.clear();
    await offlineDb.mailThreads.where('account').equals(account).delete();
    await offlineDb.mailBodies.where('account').equals(account).delete();
  });
}

/** Forgets all mail on this device, and the key that sealed it. */
export function emptyDeviceMail(): Promise<void> {
  keyPromise = null;
  return quietly(() => Promise.all([offlineDb.mailBoxes.clear(), offlineDb.mailThreads.clear(), offlineDb.mailBodies.clear(), offlineDb.mailDrafts.clear(), offlineDb.meta.delete(KEY_NAME)]));
}
