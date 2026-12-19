/**
 * @file compose.ts
 * @description The pure steps around writing a mail besides the body (which is richText.ts and richOut.ts): who a recipient chip names ("The de Vries home · Wil, Silke"), the words of the Undo toast ("Sent to Wil and Silke"), the Send later choices (Tomorrow 07:30, Monday 07:30 in the household's zone, at least a minute ahead), the words of the status line ("1 draft · 1 scheduled for Monday 07:30"), whether an address is worth sending to, adding people to a recipient list without doubles, and which account a new mail starts from (the one whose folder is on screen). Nothing here talks to the server.
 * Used by: the compose store and the compose screens.
 */
import dayjs from 'dayjs';
import { addDays, dayLabel } from './calendarDates';
import type { OutboxRow, Recipient } from '@/api/composeTypes';
import type { MailFolder } from '@/api/mailTypes';
import { shortName } from './mailSelect';

export const isHome = (r: Recipient): boolean => r.home !== '';

const firstName = (name: string, inContacts = false): string => shortName(name, inContacts);

/** The chip's second line: a home's members ("Wil, Silke"), nothing for a person. */
export function memberLine(r: Recipient): string {
  return isHome(r) ? r.members.map((m) => firstName(m.name || m.address, true)).join(', ') : '';
}

/** Who the toast says it went to: the first names of everyone, a home as its members. */
export function sentNames(to: readonly Recipient[]): string {
  const names = to.flatMap((r) => (isHome(r) ? r.members.map((m) => firstName(m.name || m.address, true)) : [firstName(r.name || r.address, r.card !== '')]));
  const unique = names.filter((n, i) => names.indexOf(n) === i);
  if (unique.length <= 1) return unique.join('');
  if (unique.length > 3) return `${unique.slice(0, 2).join(', ')} and ${unique.length - 2} others`;
  return `${unique.slice(0, -1).join(', ')} and ${unique[unique.length - 1] ?? ''}`;
}

/** The addresses of a recipient list, a home as its members: what the message goes to. */
export function addressesOf(list: readonly Recipient[]): string[] {
  return list.flatMap((r) => (isHome(r) ? r.members.map((m) => m.address) : [r.address])).filter((a) => a !== '');
}

/** `list` with `more` added at its end; a home already there (by its card) or an address already there (in any case) is not added twice. */
export function withRecipients(list: readonly Recipient[], more: readonly Recipient[]): Recipient[] {
  const key = (r: Recipient) => (isHome(r) ? `home:${r.home}` : `address:${r.address.trim().toLowerCase()}`);
  const out = [...list];
  const seen = new Set(out.map(key));
  for (const r of more) {
    if (seen.has(key(r))) continue;
    seen.add(key(r));
    out.push(r);
  }
  return out;
}

const ADDRESS = /^[^\s@<>]+@[^\s@<>]+\.[^\s@<>]+$/;

/** Whether typed text is an address the field can take as it is. */
export function looksLikeAddress(text: string): boolean {
  return ADDRESS.test(text.trim());
}

export interface LaterChoice {
  id: string;
  label: string;
  /** RFC 3339 with the zone's offset. */
  at: string;
}

const MIN_AHEAD_MINUTES = 1;

function zoned(date: string, time: string, tz: string): dayjs.Dayjs {
  return dayjs.tz(`${date} ${time}`, tz);
}

/** The date of `now` in the zone, `YYYY-MM-DD`. */
function today(now: Date, tz: string): string {
  return dayjs(now).tz(tz).format('YYYY-MM-DD');
}

/** Today's ready times are left out when they would sit too close to now: the afternoon from 13:00, the evening from 18:00. */
const AFTERNOON_UNTIL = 13 * 60;
const EVENING_UNTIL = 18 * 60;

/** The Send later menu's ready choices, in the order of Snooze: in 1 hour, this afternoon 14:00 (before 13:00) or this evening 19:00 (before 18:00), tomorrow 07:30 and the next Monday 07:30 (a Monday today counts as next week). */
export function laterChoices(now: Date, tz: string): LaterChoice[] {
  const date = today(now, tz);
  const weekday = dayjs.tz(`${date} 12:00`, tz).day();
  const toMonday = ((8 - weekday) % 7) || 7;
  const tomorrow = addDays(date, 1);
  const monday = addDays(date, toMonday);
  const local = dayjs(now).tz(tz);
  const minutes = local.hour() * 60 + local.minute();
  const choices: LaterChoice[] = [{ id: 'hour', label: 'In 1 hour', at: local.add(1, 'hour').format() }];
  if (minutes < AFTERNOON_UNTIL) choices.push({ id: 'afternoon', label: 'This afternoon 14:00', at: zoned(date, '14:00', tz).format() });
  else if (minutes < EVENING_UNTIL) choices.push({ id: 'evening', label: 'This evening 19:00', at: zoned(date, '19:00', tz).format() });
  choices.push({ id: 'tomorrow', label: 'Tomorrow 07:30', at: zoned(tomorrow, '07:30', tz).format() });
  if (monday !== tomorrow) choices.push({ id: 'monday', label: 'Monday 07:30', at: zoned(monday, '07:30', tz).format() });
  return choices;
}

/** A time the person picked (`2026-11-16T07:30` from a datetime-local field) as an instant, or null when it is not at least a minute ahead or over a year away. */
export function pickedTime(value: string, now: Date, tz: string): string | null {
  const m = /^(\d{4}-\d{2}-\d{2})T(\d{2}:\d{2})$/.exec(value);
  if (!m?.[1] || !m[2]) return null;
  const at = zoned(m[1], m[2], tz);
  if (!at.isValid()) return null;
  const ahead = at.valueOf() - now.getTime();
  if (ahead < MIN_AHEAD_MINUTES * 60_000 || ahead > 365 * 86_400_000) return null;
  return at.format();
}

/** "Monday 07:30" for an instant in the zone's own clock (`2026-11-16T07:30:00+01:00`), "Tomorrow 07:30" or "today 18:00" next to now. */
export function laterWords(instant: string, today_: string): string {
  const date = instant.slice(0, 10);
  const time = instant.slice(11, 16);
  if (date === today_) return `today ${time}`;
  if (date === addDays(today_, 1)) return `tomorrow ${time}`;
  const diff = (dayjs.utc(date).valueOf() - dayjs.utc(today_).valueOf()) / 86_400_000;
  if (diff > 0 && diff <= 7) return `${dayjs.utc(date).format('dddd')} ${time}`;
  return `${dayLabel(date)} ${time}`;
}

/** The status line's compose words: "1 draft", "1 scheduled for Monday 07:30", "2 scheduled" (an empty list says nothing). */
export function mailStatusParts(drafts: number, outbox: readonly OutboxRow[], today_: string): string[] {
  const parts: string[] = [];
  if (drafts > 0) parts.push(`${drafts} ${drafts === 1 ? 'draft' : 'drafts'}`);
  const scheduled = outbox.filter((r) => r.sendAt !== null && r.state !== 'failed');
  const first = scheduled.map((r) => r.sendAt ?? '').sort()[0];
  if (scheduled.length === 1 && first) parts.push(`1 scheduled for ${laterWords(first, today_)}`);
  else if (scheduled.length > 1) parts.push(`${scheduled.length} scheduled, the first for ${laterWords(first ?? '', today_)}`);
  const failed = outbox.filter((r) => r.state === 'failed').length;
  if (failed > 0) parts.push(`${failed} not sent`);
  return parts;
}

/** The size of an attachment as a person reads it. */
export function sizeLabel(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${Math.round(bytes / 1024)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

/** The message a reply or forward is about: the newest one from someone else, else the newest. */
export function replyTarget<T extends { from: { me: boolean } }>(messages: readonly T[]): T | null {
  return [...messages].reverse().find((m) => !m.from.me) ?? messages[messages.length - 1] ?? null;
}

/** The account whose folder is on screen (`/mail/folders/<id>`, also with a thread open), which a new mail starts from; empty elsewhere, or when the folder's account is not known yet (the server then picks the person's first account). */
export function accountOnScreen(pathname: string, folders: Readonly<Record<string, readonly MailFolder[]>>): string {
  const m = /^\/mail\/folders\/([^/]+)/.exec(pathname);
  if (!m?.[1]) return '';
  const id = decodeURIComponent(m[1]);
  for (const [account, list] of Object.entries(folders)) if (list.some((f) => f.id === id)) return account;
  return '';
}
