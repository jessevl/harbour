/**
 * @file guests.ts
 * @description The guests of an event as the panel shows them: the people invited as recipient chips for the shared address field, the attendee list written back when the chips change (a guest who stays keeps their answer, a new one has none yet), and each answer in words.
 * Used by: the event panel's guest section.
 */
import type { Recipient } from '@/api/composeTypes';
import { addressesOf } from '@/lib/compose';

export interface Guest {
  email: string;
  name?: string;
  partstat?: string;
  role?: string;
}

/** The guests as chips: a name when there is one, else the address. */
export function guestRecipients(guests: readonly Guest[]): Recipient[] {
  return guests.map((g) => ({ name: g.name ?? '', address: g.email, card: '', home: '', members: [] }));
}

/** The guests after the chips changed. Homes expand to their adults; a guest already invited keeps their answer. */
export function guestsAfter(current: readonly Guest[], chips: readonly Recipient[]): Guest[] {
  const byAddress = new Map(current.map((g) => [g.email.toLowerCase(), g]));
  const out: Guest[] = [];
  const seen = new Set<string>();
  const nameOf = (address: string): string => chips.find((c) => c.address.toLowerCase() === address.toLowerCase())?.name ?? chips.flatMap((c) => c.members).find((m) => m.address.toLowerCase() === address.toLowerCase())?.name ?? '';
  for (const address of addressesOf(chips)) {
    const key = address.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    const kept = byAddress.get(key);
    if (kept) {
      out.push(kept);
      continue;
    }
    const name = nameOf(address);
    out.push(name && name !== address ? { email: address, name } : { email: address });
  }
  return out;
}

/** What a guest answered, in words. */
export function answerLabel(partstat: string | undefined): string {
  switch ((partstat ?? '').toLowerCase()) {
    case 'accepted':
      return 'Accepted';
    case 'tentative':
      return 'Maybe';
    case 'declined':
      return 'Declined';
    default:
      return 'No answer yet';
  }
}

/** The attendee list written for a new event: each guest has not answered yet. */
export function attendeesOf(guests: readonly Guest[] | undefined): Array<{ email: string; name?: string; partstat: string; role: string }> {
  return (guests ?? []).map((g) => ({ email: g.email, ...(g.name ? { name: g.name } : {}), partstat: 'needs-action', role: 'req-participant' }));
}
