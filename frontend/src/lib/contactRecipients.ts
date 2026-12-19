/**
 * @file contactRecipients.ts
 * @description Who a mail from Contacts goes to, as compose's recipients: a person at their preferred address (else the first), and a home as one home chip with its adults (parents and sitters) that have an address, as the recipient search answers a home (compose.md, "Recipients"). Also whether the signed-in person writes in Harbour or through a `mailto:` link: adults with a mail account (their own or the Home mailbox) write in Harbour; kids, and adults with no account, get the link.
 * Used by: the contacts screens (the row menu, the phone's swipe, the card's Write and Message all) through useWriteTo.
 */
import type { Recipient } from '@/api/composeTypes';
import type { Card } from '@/api/davTypes';
import type { Role } from '@/api/types';

const ADULT_ROLES = new Set(['parent', 'sitter']);

/** The address a card is written to: the preferred one, else the first; empty when it has none. */
export function addressOf(card: Card): string {
  return card.emails?.find((e) => e.pref)?.value ?? card.emails?.[0]?.value ?? '';
}

/** A person as a recipient, at `address` (else their own address); null without one. */
export function personRecipient(card: Card, address = addressOf(card)): Recipient | null {
  const to = address.trim();
  return to === '' ? null : { name: card.name.full, address: to, card: card.uid, home: '', members: [] };
}

/** A home as one recipient: its adults with an address; null when none of them has one. */
export function homeRecipient(home: Card, byId: ReadonlyMap<string, Card>): Recipient | null {
  const members = (home.members ?? []).flatMap((m) => {
    const member = m.id ? byId.get(m.id) : undefined;
    const address = member ? addressOf(member) : '';
    return member && address && ADULT_ROLES.has(m.role) ? [{ name: member.name.full, address, role: m.role }] : [];
  });
  return members.length === 0 ? null : { name: home.name.full, address: '', card: '', home: home.uid, members };
}

/** Who a card's Write goes to: the home chip for a home, the person for anyone else; empty when there is nobody to write to. */
export function recipientsOf(card: Card, byId: ReadonlyMap<string, Card>): Recipient[] {
  const one = card.kind === 'group' ? homeRecipient(card, byId) : personRecipient(card);
  return one ? [one] : [];
}

export interface MailState {
  /** The server said mail is not for this person. */
  forbidden: boolean;
  /** How many accounts they read (their own and the Home mailbox). */
  accounts: number;
}

/** Whether a mail is written in Harbour's compose (else a `mailto:` link opens the device's mail app). */
export function writesInHarbour(role: Role | undefined, mail: MailState): boolean {
  return role === 'adult' && !mail.forbidden && mail.accounts > 0;
}
