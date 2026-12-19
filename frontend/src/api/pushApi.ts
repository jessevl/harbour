/**
 * @file pushApi.ts
 * @description The typed client of docs/api/push.md: the VAPID public key, this person's push subscriptions (list, add, change what a device is told, remove). Every answer is parsed without casts.
 * Used by: the push store.
 */
import { pb } from './client';
import { isRecord, str } from './parse';

/** The groups a device can be told about. */
export const PUSH_KINDS = ['care', 'mail', 'reminder'] as const;
export type PushKind = (typeof PUSH_KINDS)[number];

export interface PushSubscriptionInfo {
  id: string;
  endpoint: string;
  label: string;
  lastUsedAt: string;
  kinds: PushKind[];
  /** Mail account ids the device is narrowed to; empty means every account the person reads. */
  mailAccounts: string[];
  /** Whether a mail notice shows sender and subject. */
  preview: boolean;
}

export interface PushChange {
  kinds?: PushKind[];
  mailAccounts?: string[];
  preview?: boolean;
  label?: string;
}

function parseSubscription(data: unknown): PushSubscriptionInfo {
  const d = isRecord(data) ? data : {};
  const given: unknown[] = Array.isArray(d.kinds) ? d.kinds : ['care'];
  return {
    id: str(d.id),
    endpoint: str(d.endpoint),
    label: str(d.label),
    lastUsedAt: str(d.lastUsedAt),
    kinds: PUSH_KINDS.filter((k) => given.includes(k)),
    mailAccounts: Array.isArray(d.mailAccounts) ? d.mailAccounts.filter((a): a is string => typeof a === 'string') : [],
    preview: d.preview !== false,
  };
}

export async function getPushKey(): Promise<string> {
  const data: unknown = await pb.send('/api/push/key', { method: 'GET' });
  return isRecord(data) ? str(data.publicKey) : '';
}

export async function listPushSubscriptions(): Promise<PushSubscriptionInfo[]> {
  const data: unknown = await pb.send('/api/push/subscriptions', { method: 'GET' });
  return Array.isArray(data) ? data.map(parseSubscription) : [];
}

export interface NewPushSubscription {
  endpoint: string;
  keys: { p256dh: string; auth: string };
  label: string;
}

/** Subscribes this device; the same endpoint again replaces its row. Returns the new subscription's id. */
export async function addPushSubscription(input: NewPushSubscription): Promise<string> {
  const data: unknown = await pb.send('/api/push/subscriptions', { method: 'POST', body: { ...input } });
  return isRecord(data) ? str(data.id) : '';
}

export async function patchPushSubscription(id: string, change: PushChange): Promise<PushSubscriptionInfo> {
  return parseSubscription(await pb.send(`/api/push/subscriptions/${encodeURIComponent(id)}`, { method: 'PATCH', body: { ...change } }));
}

export async function removePushSubscription(id: string): Promise<void> {
  await pb.send(`/api/push/subscriptions/${encodeURIComponent(id)}`, { method: 'DELETE' });
}
