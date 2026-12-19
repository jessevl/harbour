/**
 * @file contactMenu.ts
 * @description The right-click menu of a card in the contacts list, as a pure list, every item with a line icon: Open, Write a mail (to the person at their preferred address, or to a home as one home chip), Call (the first number), Copy the email address and the phone number (each only when the card has one), Move to… (the folders of its address book, the current one checked) and Delete. A card in a read-only book offers Open and the copies: items a person may not use are left out, not disabled.
 * Used by: the contacts list (useContactMenus, and its rows for the phone's swipes).
 */
import type { ContextMenuItem } from '@frameer/components';
import type { Recipient } from '@/api/composeTypes';
import type { Card } from '@/api/davTypes';

export interface ContactMenuContext {
  /** The folders of the card's address book. */
  folders: readonly { id: string; name: string }[];
  /** The card's book may be changed. */
  writable: boolean;
  /** Who Write a mail goes to: the person, or the home as one home chip (lib/contactRecipients); empty leaves it out. */
  to: readonly Recipient[];
  actions: {
    open: () => void;
    write: (to: readonly Recipient[]) => void;
    call: (number: string) => void;
    copy: (text: string, what: string) => void;
    move: (folder: string) => void;
    remove: () => void;
  };
}

/** The address and number a card is reached at: the preferred one, else the first. Empty when it has none. */
export function reachOf(card: Card): { email: string; phone: string } {
  return { email: card.emails?.find((e) => e.pref)?.value ?? card.emails?.[0]?.value ?? '', phone: card.phones?.find((p) => p.pref)?.value ?? card.phones?.[0]?.value ?? '' };
}

export function contactMenu(card: Card, { folders, writable, to, actions }: ContactMenuContext): ContextMenuItem[] {
  const { email, phone } = reachOf(card);
  const items: ContextMenuItem[] = [{ id: 'open', label: 'Open', line: 'open', onClick: actions.open }];
  if (to.length > 0) items.push({ id: 'write', label: 'Write a mail', line: 'write', onClick: () => actions.write(to) });
  if (phone) items.push({ id: 'call', label: 'Call', line: 'phone', ...(to.length > 0 ? {} : { divider: true }), onClick: () => actions.call(phone) });
  if (email) items.push({ id: 'copy-email', label: 'Copy the email address', line: 'clipboard', divider: true, onClick: () => actions.copy(email, 'The email address') });
  if (phone) items.push({ id: 'copy-phone', label: 'Copy the phone number', line: 'clipboard', onClick: () => actions.copy(phone, 'The phone number') });
  if (writable && folders.length > 1) {
    items.push({
      id: 'move',
      label: 'Move to…',
      line: 'moveto',
      divider: true,
      onClick: () => undefined,
      children: folders.map((f) => ({ id: `move-${f.id}`, label: f.name, line: 'folder', checked: card.folder === f.id, onClick: () => actions.move(f.id) })),
    });
  }
  if (writable) items.push({ id: 'delete', label: 'Delete', line: 'trash', variant: 'danger', divider: true, onClick: actions.remove });
  return items;
}
