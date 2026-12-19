/**
 * @file mailto.ts
 * @description Harbour as the browser's `mailto:` handler: the browser opens `/mail/compose?to=<the whole mailto URL>` (navigator.registerProtocolHandler fills `%s` with it, escaped), and this reads that URL as RFC 6068 says: the addresses before `?`, then `to`, `cc`, `bcc`, `subject` and `body` (other headers are left out; percent-escapes are UTF-8). Addresses become recipients (one that is not an address stays as a marked chip, as typed text does), and the body goes above the draft's signature. Pure, so the route, the Settings button and the tests agree.
 * Used by: the `/mail/compose` route and Settings › Mail accounts.
 */
import type { Recipient } from '@/api/composeTypes';
import { modelHtml } from './richOut';
import { textToModel } from './richRead';
import { invalidRecipient, readRecipients } from './recipientText';

/** The URL the browser is asked to open for a `mailto:` link; `%s` is the link. */
export const MAILTO_HANDLER = '/mail/compose?to=%s';

export interface Mailto {
  to: Recipient[];
  cc: Recipient[];
  bcc: Recipient[];
  subject: string;
  body: string;
}

/** Percent-decoding that never throws: a broken escape stays as written. */
function decode(text: string): string {
  try {
    return decodeURIComponent(text);
  } catch {
    return text;
  }
}

function recipients(parts: readonly string[]): Recipient[] {
  const out: Recipient[] = [];
  for (const part of parts) {
    const { people, invalid } = readRecipients(part);
    for (const r of [...people, ...invalid.map(invalidRecipient)]) if (!out.some((o) => o.address.toLowerCase() === r.address.toLowerCase())) out.push(r);
  }
  return out;
}

/** Reads a `mailto:` URL (or a bare address list, which a hand-typed `/mail/compose?to=` may hold). */
export function parseMailto(raw: string): Mailto {
  const url = raw.trim().replace(/^mailto:/i, '');
  const at = url.indexOf('?');
  const path = at < 0 ? url : url.slice(0, at);
  const query = at < 0 ? '' : url.slice(at + 1);
  const to = [decode(path)];
  const cc: string[] = [];
  const bcc: string[] = [];
  let subject = '';
  let body = '';
  for (const pair of query.split('&')) {
    if (!pair) continue;
    const eq = pair.indexOf('=');
    const name = decode(eq < 0 ? pair : pair.slice(0, eq)).toLowerCase();
    // A '+' is a plus in a mailto URL (RFC 6068), not a space as in a form.
    const value = decode(eq < 0 ? '' : pair.slice(eq + 1));
    if (name === 'to') to.push(value);
    else if (name === 'cc') cc.push(value);
    else if (name === 'bcc') bcc.push(value);
    else if (name === 'subject' && !subject) subject = value;
    else if (name === 'body' && !body) body = value;
  }
  return { to: recipients(to), cc: recipients(cc), bcc: recipients(bcc), subject: subject.replace(/[\r\n]+/g, ' ').trim(), body: body.replace(/\r\n/g, '\n') };
}

/** The draft's body with the link's text above it: a new draft starts with an empty line for the cursor and then the signature, and the text takes that line's place. */
export function withMailtoBody(draftHtml: string, body: string): string {
  if (body.trim() === '') return draftHtml;
  const text = modelHtml(textToModel(body));
  const cursor = '<p><br></p>';
  return text + (draftHtml.startsWith(cursor) ? draftHtml.slice(cursor.length) : draftHtml);
}

/** Whether this browser can be asked to open `mailto:` links in Harbour (not in a test, not in Firefox on Android, not in Safari). */
export function canHandleMailto(nav: Partial<Pick<Navigator, 'registerProtocolHandler'>> | undefined = typeof navigator === 'undefined' ? undefined : navigator): boolean {
  return typeof nav?.registerProtocolHandler === 'function';
}
