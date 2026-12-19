/**
 * @file paletteSearch.ts
 * @description The pure rules of the command palette (Cmd+K): the actions it offers (the open thread's own actions: Archive, Snooze…, Move to…, Reply all, Remind me… and the rest, run through the thread's keys; `search: koos` for a mail search; go to a place, new mail, new event, a Settings page, and "Finish setting up" while the person's onboarding is not done), how a typed query ranks them and the cards of the address book, when a query is long enough to ask the server, and how the answers of the three sources become rows in groups (paletteLocal does the same from what the device holds). Kept apart from the UI so the ranking is unit tested and nothing in it touches the network.
 * Used by: CommandPalette and usePaletteSearch.
 */
import type { Card, Instance } from '@/api/davTypes';
import type { EventHit } from '@/api/calendarSearchApi';
import type { SearchHit } from '@/api/mailTypes';
import { hitInstance } from '@/lib/agenda';
import { subjectOf } from '@/lib/mailSelect';
import { GO_TARGETS } from '@/lib/goTargets';
import { SETTINGS_GROUPS } from '@/lib/settingsSections';

export type PaletteGroup = 'Actions' | 'Mail' | 'Events' | 'Contacts';

/** What choosing a row does: go to a path, run a named action, open a mail thread (through its search) or open a card. */
export type PaletteTarget = { kind: 'go'; href: string } | { kind: 'action'; name: 'new-mail' | 'new-event' } | { kind: 'key'; id: string } | { kind: 'search'; q: string } | { kind: 'thread'; thread: string; q: string } | { kind: 'contact'; id: string };

export interface PaletteRow {
  id: string;
  group: PaletteGroup;
  label: string;
  detail: string;
  target: PaletteTarget;
}

/** The shortest query that asks the server; a letter finds too much to be worth a request. */
export const MIN_REMOTE = 2;
/** Rows per remote group. */
export const PER_GROUP = 5;

export const wantsRemote = (query: string): boolean => query.trim().length >= MIN_REMOTE;

/** 0 when the text starts with the word, 1 when a word of it does, 2 when it holds it, null when it does not. */
function wordRank(text: string, word: string): number | null {
  if (text.startsWith(word)) return 0;
  if (text.includes(` ${word}`)) return 1;
  return text.includes(word) ? 2 : null;
}

/** The rank of a label (and extra words) against a query: every word has to match; lower is better; null is no match. A word found only in the extra words ranks after any found in the label. */
export function rank(query: string, label: string, keywords = ''): number | null {
  const words = query.toLocaleLowerCase().split(/\s+/).filter(Boolean);
  if (words.length === 0) return null;
  const text = label.toLocaleLowerCase();
  const extra = keywords.toLocaleLowerCase();
  let total = 0;
  for (const word of words) {
    const own = wordRank(text, word);
    if (own !== null) {
      total += own;
      continue;
    }
    const other = wordRank(extra, word);
    if (other === null) return null;
    total += 3 + other;
  }
  return total;
}

interface ActionDef {
  id: string;
  label: string;
  keywords: string;
  target: PaletteTarget;
  /** The key that does the same, shown at the row's end. */
  hint?: string;
}

const ACTIONS: readonly ActionDef[] = [
  { id: 'new-mail', label: 'New mail', keywords: 'write compose email message', target: { kind: 'action', name: 'new-mail' } },
  { id: 'new-event', label: 'New event', keywords: 'add calendar appointment plan', target: { kind: 'action', name: 'new-event' } },
  ...GO_TARGETS.map((t): ActionDef => ({ id: `go-${t.key}`, label: `Go to ${t.label}`, keywords: t.label, target: { kind: 'go', href: t.href } })),
  ...SETTINGS_GROUPS.flatMap((g) => g.sections).map((s): ActionDef => ({ id: `settings-${s.id}`, label: `Settings: ${s.label}`, keywords: s.description, target: { kind: 'go', href: `/settings/${s.id}` } })),
];

/** What the open thread offers: each is the thread's own key (shortcuts.ts) and is listed only while the mail page has a handler for it, so the palette never shows what would do nothing. */
const THREAD_ACTIONS: readonly ActionDef[] = [
  { id: 'thread-archive', label: 'Archive', keywords: 'done clear inbox thread', target: { kind: 'key', id: 'mail.archive' }, hint: 'E' },
  { id: 'thread-snooze', label: 'Snooze…', keywords: 'later wake thread', target: { kind: 'key', id: 'mail.snooze' }, hint: 'B' },
  { id: 'thread-move', label: 'Move to…', keywords: 'folder label spam trash thread', target: { kind: 'key', id: 'mail.move' }, hint: 'V' },
  { id: 'thread-reply-all', label: 'Reply all', keywords: 'answer everyone thread', target: { kind: 'key', id: 'mail.replyAll' }, hint: 'A' },
  { id: 'thread-reply', label: 'Reply', keywords: 'answer sender thread', target: { kind: 'key', id: 'mail.reply' }, hint: 'R' },
  { id: 'thread-forward', label: 'Forward', keywords: 'send on thread', target: { kind: 'key', id: 'mail.forward' }, hint: 'F' },
  { id: 'thread-remind', label: 'Remind me…', keywords: 'follow up no reply waiting thread', target: { kind: 'key', id: 'mail.remind' }, hint: 'H' },
  { id: 'thread-mute', label: 'Mute or unmute', keywords: 'silence thread', target: { kind: 'key', id: 'mail.mute' }, hint: 'M' },
];

/** `search: koos`, `find: koos` or `s: koos`: the words after the prefix, for a mail search; null when the text has no such prefix. */
export function searchPrefix(query: string): string | null {
  const m = /^(?:search|find|s)\s*:\s*(.+)$/i.exec(query.trim());
  return m?.[1]?.trim() || null;
}

/** Offered only while the person's onboarding is not done; it opens /onboarding, which resumes at the saved step. */
const FINISH_SETUP: ActionDef = { id: 'finish-setup', label: 'Finish setting up', keywords: 'onboarding connect bring in mail calendar contacts', target: { kind: 'go', href: '/onboarding' } };

const toRows = (defs: readonly ActionDef[]): PaletteRow[] => defs.map((d) => ({ id: d.id, group: 'Actions', label: d.label, detail: d.hint ?? '', target: d.target }));

/** The actions that match, best first; with no query, the ones worth offering at once (Finish setting up when offered, new mail, new event and the places). */
export function searchActions(query: string, finishSetup = false, keys: ReadonlySet<string> = new Set()): PaletteRow[] {
  const thread = THREAD_ACTIONS.filter((a) => a.target.kind === 'key' && keys.has(a.target.id));
  const actions = [...thread, ...(finishSetup ? [FINISH_SETUP, ...ACTIONS] : ACTIONS)];
  const typed = searchPrefix(query);
  if (typed !== null) return [{ id: 'mail-search', group: 'Actions', label: `Search mail for ${typed}`, detail: '', target: { kind: 'search', q: typed } }];
  if (query.trim() === '') return toRows(actions.filter((a) => !a.id.startsWith('settings-')));
  const ranked = actions.flatMap((a) => {
    const r = rank(query, a.label, a.keywords);
    return r === null ? [] : [{ a, r }];
  });
  ranked.sort((x, y) => x.r - y.r);
  return toRows(ranked.map((x) => x.a)).slice(0, 8);
}

/** The cards that match by name, nickname, organisation or address, best first (a name that starts with the query before one that holds it). */
export function searchPeople(cards: readonly Card[], query: string): PaletteRow[] {
  const ranked = cards.flatMap((card) => {
    const own = [card.name.full, card.nickname ?? ''].join(' ');
    const extra = [card.org ?? '', ...(card.emails ?? []).map((e) => e.value)].join(' ');
    const r = rank(query, own, extra);
    return r === null ? [] : [{ card, r }];
  });
  ranked.sort((x, y) => x.r - y.r || x.card.name.full.localeCompare(y.card.name.full, 'en'));
  return ranked.slice(0, PER_GROUP).map(({ card }) => ({
    id: `contact-${card.id}`,
    group: 'Contacts',
    label: card.name.full,
    detail: card.emails?.[0]?.value ?? card.org ?? '',
    target: { kind: 'contact', id: card.id },
  }));
}

const DAY = new Intl.DateTimeFormat('en-GB', { weekday: 'short', day: 'numeric', month: 'short', timeZone: 'UTC' });

/** "Fri 13 Nov, 09:30" (the date alone for an all-day event), read off the RFC 3339 text so no zone shifts it. */
export function whenText(start: string, allDay: boolean): string {
  const day = DAY.format(new Date(`${start.slice(0, 10)}T00:00:00Z`));
  return allDay ? day : `${day}, ${start.slice(11, 16)}`;
}

/** The row of one instance of an event, the same whether the device or the server found it. `objectId` is the event's id. */
export function instanceRow(instance: Instance, objectId: string): PaletteRow {
  return {
    id: `event-${objectId}`,
    group: 'Events',
    label: instance.summary,
    detail: whenText(instance.start, instance.allDay),
    target: { kind: 'go', href: `/calendar?date=${instance.start.slice(0, 10)}&event=${encodeURIComponent(objectId)}` },
  };
}

export function eventRows(hits: readonly EventHit[]): PaletteRow[] {
  return hits.slice(0, PER_GROUP).flatMap((hit): PaletteRow[] => {
    const instance = hitInstance(hit);
    return instance ? [instanceRow(instance, hit.object.id)] : [];
  });
}

/** The row of one mail thread: found by the index or held on the device. `q` is what the thread opens through. */
export function mailRow(thread: string, subject: string, from: string, q: string): PaletteRow {
  return { id: `mail-${thread}`, group: 'Mail', label: subjectOf(subject), detail: from, target: { kind: 'thread', thread, q } };
}

/** One row per thread (the index answers per message), the first five. */
export function mailRows(hits: readonly SearchHit[], q: string): PaletteRow[] {
  const seen = new Set<string>();
  const rows: PaletteRow[] = [];
  for (const hit of hits) {
    if (seen.has(hit.thread)) continue;
    seen.add(hit.thread);
    rows.push(mailRow(hit.thread, hit.subject, hit.from.name || hit.from.address, q));
    if (rows.length === PER_GROUP) break;
  }
  return rows;
}
