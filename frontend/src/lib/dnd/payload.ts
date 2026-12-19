/**
 * @file payload.ts
 * @description What a drag carries, as one typed union, and how it is written to the browser's drag data: a Harbour MIME type per kind (so only Harbour's own targets accept it) plus `text/plain` (the subject, or "Name <address>"), so a drop into another app gives text.
 * Used by: lib/dnd (sources and targets), the drag sources in mail, contacts and meals.
 */
import type { Meal } from '@/api/davTypes';
import type { ThreadRow } from '@/api/mailTypes';

export const DND_MIME = {
  thread: 'application/x-harbour-thread',
  contact: 'application/x-harbour-contact',
  address: 'application/x-harbour-address',
  dinner: 'application/x-harbour-dinner',
} as const;

/** The part of a thread row the rules need. */
export type DraggedThread = Pick<ThreadRow, 'id' | 'account' | 'subject' | 'folders' | 'inbox' | 'chip' | 'home'>;

/** The field an address chip was dragged from; absent for an address in a message header. */
export type RecipientSlot = 'to' | 'cc' | 'bcc';

export type DragPayload =
  | { kind: 'thread'; thread: DraggedThread }
  /** An attachment chip: the mail it came from (by Message-ID), its account when known, and its file name. */
  | { kind: 'attachment'; subject: string; messageId: string; name: string; account?: string }
  | { kind: 'contact'; name: string; address: string }
  | { kind: 'address'; name: string; address: string; from?: RecipientSlot }
  | { kind: 'dinner'; meal: Meal };

/** "Name <address>", or the bare address. */
export function addressText(name: string, address: string): string {
  return name && name !== address ? `${name} <${address}>` : address;
}

/** The plain text a drop into another app gets. */
export function payloadText(payload: DragPayload): string {
  switch (payload.kind) {
    case 'thread':
      return payload.thread.subject;
    case 'attachment':
      return payload.name;
    case 'contact':
    case 'address':
      return addressText(payload.name, payload.address);
    case 'dinner':
      return payload.meal.dish || payload.meal.reason || 'Dinner';
  }
}

export function payloadMime(payload: DragPayload): string {
  switch (payload.kind) {
    case 'thread':
    case 'attachment':
      return DND_MIME.thread;
    case 'contact':
      return DND_MIME.contact;
    case 'address':
      return DND_MIME.address;
    case 'dinner':
      return DND_MIME.dinner;
  }
}
