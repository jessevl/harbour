/**
 * @file recipientText.ts
 * @description Text typed or pasted into To, Cc or Bcc, read as recipients: "Wil de Vries <wil@example.org>", a bare address, "Wil wil@example.org", and lists of them split by commas, semicolons or new lines (a comma inside quotes or angle brackets is part of the name). What is not an address is kept as written, as an invalid recipient: its chip is marked and Send refuses it with a sentence that names it. Nothing here talks to the server.
 * Used by: the recipient field and the compose store.
 */
import type { Draft, Recipient } from '@/api/composeTypes';
import { isHome, looksLikeAddress } from './compose';

export interface ReadRecipients {
  people: Recipient[];
  /** The parts that are not an address, as written. */
  invalid: string[];
}

/** Splits at commas, semicolons and new lines that are outside quotes and angle brackets. */
function split(text: string): string[] {
  const parts: string[] = [];
  let quoted = false;
  let angled = false;
  let current = '';
  for (const ch of text) {
    if (ch === '"') quoted = !quoted;
    else if (ch === '<' && !quoted) angled = true;
    else if (ch === '>' && !quoted) angled = false;
    if (!quoted && !angled && (ch === ',' || ch === ';' || ch === '\n' || ch === '\r')) {
      parts.push(current);
      current = '';
    } else current += ch;
  }
  parts.push(current);
  return parts.map((p) => p.trim()).filter((p) => p !== '');
}

const unquote = (name: string): string => name.trim().replace(/^"(.*)"$/, '$1').replace(/^'(.*)'$/, '$1').trim();
const bare = (address: string): string => address.trim().replace(/^mailto:/i, '');

function person(name: string, address: string): Recipient {
  return { name: name || address, address, card: '', home: '', members: [] };
}

/** One part: "Name <address>", "Name address" or an address. */
function readOne(part: string): Recipient | null {
  const angled = /^(.*?)<([^<>]*)>\s*$/.exec(part);
  if (angled) {
    const address = bare(angled[2] ?? '');
    return looksLikeAddress(address) ? person(unquote(angled[1] ?? ''), address) : null;
  }
  if (looksLikeAddress(bare(part))) return person('', bare(part));
  const words = part.split(/\s+/);
  const last = bare(words[words.length - 1] ?? '');
  if (words.length > 1 && looksLikeAddress(last)) return person(unquote(words.slice(0, -1).join(' ')), last);
  return null;
}

/** Reads text as recipients, in order, without the same address twice. */
export function readRecipients(text: string): ReadRecipients {
  const people: Recipient[] = [];
  const invalid: string[] = [];
  for (const part of split(text)) {
    const r = readOne(part);
    if (!r) invalid.push(part);
    else if (!people.some((p) => p.address.toLowerCase() === r.address.toLowerCase())) people.push(r);
  }
  return { people, invalid };
}

/** Whether pasted text is worth reading as recipients at once (a list, or something with an address), rather than as the start of a search. */
export function looksLikeRecipients(text: string): boolean {
  return /[,;\n@<]/.test(text);
}

/** Text that is not an address, kept as a chip so it is seen and can be corrected. */
export function invalidRecipient(text: string): Recipient {
  return { name: text, address: text, card: '', home: '', members: [] };
}

/** A person whose address is not an address (a home is never one). */
export function isInvalidRecipient(r: Recipient): boolean {
  return !isHome(r) && !looksLikeAddress(r.address);
}

/** What in To, Cc and Bcc is not an address, as written: Send refuses while there is any. */
export function invalidRecipients(d: Pick<Draft, 'to' | 'cc' | 'bcc'>): string[] {
  return [...d.to, ...d.cc, ...d.bcc].filter(isInvalidRecipient).map((r) => r.address || r.name);
}
