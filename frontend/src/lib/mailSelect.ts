/**
 * @file mailSelect.ts
 * @description The pure part of the Mail screens: the Today / This week / Earlier sections, the time a row shows, the image bar, how a conversation folds (the first line, "Show N more messages", the one before the newest, the newest open), the names of the boxes and of Updates, the box view and paths a route names (`/mail/updates` is the Inbox's Updates), "(No subject)" and what the end of a list says, the folders a thread can move to, and the list operations the optimistic Archive and moves use.
 * Used by: the mail store and the mail screens.
 */
import { BOXES, type Box, type ChipFilter, type MailAccount, type MailFolder, type MessageBody, type MessageRow, type Participant, type ThreadRow } from '@/api/mailTypes';
import { dayLabel, dayOf, clock, weekdayShort, weekStart } from './calendarDates';

const PARTICLES = new Set(['de', 'den', 'der', 'van', 'von', 'ten', 'ter', 'te', 'het', "'t", 'op', 'in', 'la', 'le', 'di', 'da', 'el', 'al', 'bin', 'ibn']);
const ARTICLES = new Set(['de', 'het', 'een', 'the', 'a', 'an', 'la', 'le', 'les', 'el']);
/** Words that make a name an organisation, a team or a service rather than a person (Dutch and English). */
const ORGANISATION_WORDS = new Set([
  'school', 'basisschool', 'gemeente', 'team', 'support', 'service', 'services', 'klantenservice', 'helpdesk', 'bank', 'club', 'vereniging', 'stichting', 'nieuwsbrief', 'newsletter', 'info', 'noreply', 'group', 'groep',
  'company', 'bv', 'nv', 'ltd', 'inc', 'gmbh', 'huisarts', 'praktijk', 'apotheek', 'zwembad', 'pool', 'rail', 'administratie', 'afdeling', 'department', 'store', 'shop', 'winkel', 'museum', 'bibliotheek', 'library',
  'fonds', 'fund', 'foundation', 'ziekenhuis', 'hospital', 'notifications', 'accounts', 'account', 'alerts', 'security', 'billing', 'orders', 'community', 'academy', 'hotel', 'restaurant', 'tandarts', 'dental',
  'fysio', 'verzekering', 'insurance', 'energie', 'energy', 'supplier', 'photographer', 'fotograaf', 'opvang', 'kinderopvang', 'bso', 'crèche', 'kerk', 'mail', 'post', 'online', 'webshop',
]);

/** Whether a display name looks like a person's: two or three capitalised words, a lower-case particle allowed between them (Jan de Vries, Koos Bakker), no organisation word, nothing but letters, and not starting with an article ("De Rozenhoek school"). */
export function looksLikeAPerson(name: string): boolean {
  const words = name.trim().split(/\s+/).filter((w) => w !== '');
  if (words.length < 2 || words.length > 5) return false;
  if (!words.every((w) => /^[\p{L}'’.-]+$/u.test(w))) return false;
  const first = words[0]?.toLowerCase() ?? '';
  if (ARTICLES.has(first)) return false;
  if (words.some((w) => ORGANISATION_WORDS.has(w.toLowerCase().replace(/[.']/g, '')))) return false;
  const caps = words.filter((w) => !PARTICLES.has(w.toLowerCase()));
  if (caps.length < 2 || caps.length > 3) return false;
  return caps.every((w) => /^\p{Lu}\p{Ll}/u.test(w));
}

/** What a sender is called in a short line ("Reply to Koos"): the first name of a person, the whole display name of anything else (an organisation, a school, a team). A name that is in the contacts as a person counts as one unless it carries an organisation word. */
export function shortName(name: string, inContacts = false): string {
  const full = name.trim();
  if (full === '' || !/\s/.test(full)) return full;
  const words = full.split(/\s+/);
  const person = looksLikeAPerson(full) || (inContacts && !ARTICLES.has(words[0]?.toLowerCase() ?? '') && !words.some((w) => ORGANISATION_WORDS.has(w.toLowerCase())));
  return person ? (words[0] ?? full) : full;
}

/** A participant by a short name: "you" for the person, else shortName of their name or address (an address is never cut). */
export function shortParticipant(p: Pick<Participant, 'name' | 'address' | 'card' | 'me'>): string {
  if (p.me) return 'you';
  return p.name.trim() === '' ? p.address : shortName(p.name, p.card !== '');
}

/** A participant's name, or their address when the message carried none. */
export function displayName(p: Pick<Participant, 'name' | 'address'>): string {
  return p.name.trim() || p.address;
}

/** What a mail without a subject is called, everywhere it shows. */
const NO_SUBJECT = '(No subject)';

/** A subject as the screens show it: "(No subject)" for one that is empty or only spaces. */
export function subjectOf(subject: string): string {
  return subject.trim() || NO_SUBJECT;
}

export interface RowSection {
  id: 'noreply' | 'woke' | 'today' | 'week' | 'earlier';
  label: string;
  rows: ThreadRow[];
}

/** Rows, newest first as the server sends them, under Today, This week (since Monday) and Earlier. A mail dated after today counts as today. */
export function groupRows(rows: readonly ThreadRow[], today: string): RowSection[] {
  const monday = weekStart(today);
  const sections: RowSection[] = [
    { id: 'today', label: 'Today', rows: [] },
    { id: 'week', label: 'This week', rows: [] },
    { id: 'earlier', label: 'Earlier', rows: [] },
  ];
  for (const row of rows) {
    const day = dayOf(row.lastDate);
    const target = day >= today ? 0 : day >= monday ? 1 : 2;
    sections[target]?.rows.push(row);
  }
  return sections.filter((section) => section.rows.length > 0);
}

/** The time a row shows: the clock today, the weekday this week, the day and month before that ("2 Nov"). */
export function rowTime(lastDate: string, today: string): string {
  const day = dayOf(lastDate);
  if (day >= today) return clock(lastDate);
  if (day >= weekStart(today)) return weekdayShort(day);
  const [, month, date] = day.split('-');
  const months = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
  return `${Number(date)} ${months[Number(month) - 1] ?? ''}`.trim();
}

/** The one quiet line over a message about what Harbour held back: "Pictures off · 1 tracker blocked · Show". The pictures part has a button to allow the sender's pictures (or take them away again); a mail with trackers but no pictures has the words only. */
export interface NoticeLine {
  text: string;
  action: { text: string; label: string; address: string; allow: boolean } | null;
}

/** `senderName` is what the person knows the sender by. Null when there is nothing to say (no remote pictures, no trackers). */
export function noticeLine(body: Pick<MessageBody, 'images' | 'trackers'>, senderName: string): NoticeLine | null {
  const { remote, blocked, sender } = body.images;
  const trackers = body.trackers.pixels + body.trackers.links;
  if (remote === 0 && trackers === 0) return null;
  const name = senderName || sender;
  const parts = [remote > 0 ? (blocked ? 'Pictures off' : 'Pictures on') : '', trackers > 0 ? `${trackers} ${trackers === 1 ? 'tracker' : 'trackers'} blocked` : ''].filter(Boolean);
  const action = remote === 0 ? null : blocked ? { text: 'Show', label: `Show pictures from ${name}`, address: sender, allow: true } : { text: 'Hide', label: `Hide pictures from ${name}`, address: sender, allow: false };
  return { text: parts.join(' · '), action };
}

export interface FoldedThread {
  /** The first message, as a line. */
  first: MessageRow | null;
  /** The ones between, behind "Show N more messages". */
  hidden: MessageRow[];
  /** The one before the newest, as a line. */
  before: MessageRow | null;
  /** The newest, open. */
  open: MessageRow | null;
}

/** Oldest first in, folded: with up to three messages every older one is a line; with four or more the middle ones hide. */
export function foldThread(messages: readonly MessageRow[]): FoldedThread {
  const n = messages.length;
  if (n === 0) return { first: null, hidden: [], before: null, open: null };
  const open = messages[n - 1] ?? null;
  if (n === 1) return { first: null, hidden: [], before: null, open };
  if (n === 2) return { first: messages[0] ?? null, hidden: [], before: null, open };
  if (n === 3) return { first: messages[0] ?? null, hidden: [], before: messages[1] ?? null, open };
  return { first: messages[0] ?? null, hidden: messages.slice(1, n - 2), before: messages[n - 2] ?? null, open };
}

export function moreMessagesLabel(count: number): string {
  return `Show ${count} more ${count === 1 ? 'message' : 'messages'}`;
}

/** `rows` without `thread`, with where it was and the row itself, so a failed Archive or move can put it back. */
export function withoutThread(rows: readonly ThreadRow[], thread: string): { rows: ThreadRow[]; index: number; row: ThreadRow | null } {
  const index = rows.findIndex((r) => r.id === thread);
  if (index < 0) return { rows: [...rows], index: -1, row: null };
  return { rows: rows.filter((_, i) => i !== index), index, row: rows[index] ?? null };
}

/** Puts a row back at its place (or at the end when the list got shorter). */
export function insertThread(rows: readonly ThreadRow[], row: ThreadRow, index: number): ThreadRow[] {
  if (rows.some((r) => r.id === row.id)) return [...rows];
  const at = Math.min(Math.max(index, 0), rows.length);
  return [...rows.slice(0, at), row, ...rows.slice(at)];
}

/** The next or previous thread's id for J and K; the current one stays at the ends. */
export function neighbour(rows: readonly Pick<ThreadRow, 'id'>[], current: string | null, step: 1 | -1): string | null {
  if (rows.length === 0) return null;
  const at = rows.findIndex((r) => r.id === current);
  if (at < 0) return rows[0]?.id ?? null;
  return rows[Math.min(rows.length - 1, Math.max(0, at + step))]?.id ?? null;
}

/** "you and Mila", "Koos, you and Mila": the people a message went to (the caller is "you"). */
export function recipientsLine(people: readonly Participant[]): string {
  const names = people.map(shortParticipant);
  if (names.length <= 1) return names.join('');
  return `${names.slice(0, -1).join(', ')} and ${names[names.length - 1] ?? ''}`;
}

/** Who a reply and a reply to all go to, as the thread's foot names them. Reply answers the sender only (a message the person sent themselves is answered to its recipients, as a mail client does); reply to all adds everyone else but the person. `all` is empty when it would be the same people as Reply. The server makes the draft with the same rules (draft_new.go replyRecipients). */
export function replyAudience(message: { from: Participant; to: readonly Participant[]; cc: readonly Participant[] }): { reply: string; all: string } {
  const once = (people: readonly Participant[]) => people.filter((p, i) => !p.me && people.findIndex((q) => q.address.toLowerCase() === p.address.toLowerCase()) === i);
  const sent = message.from.me;
  const reply = once(sent ? message.to : [message.from]);
  const all = once(sent ? [...message.to, ...message.cc] : [message.from, ...message.to, ...message.cc]);
  return { reply: recipientsLine(reply), all: all.length > reply.length ? recipientsLine(all) : '' };
}

/** When a message was sent as the header says it: "today 08:12", otherwise "Tue 3 Nov, 08:05". */
export function messageWhen(date: string, today: string): string {
  const day = dayOf(date);
  if (day >= today) return `today ${clock(date)}`;
  return `${dayLabel(day)}, ${clock(date)}`;
}

const BOX_LABELS: Record<Box, string> = { inbox: 'Inbox', snoozed: 'Snoozed', sent: 'Sent', archive: 'Archive', spam: 'Spam', trash: 'Trash' };

export function boxLabel(box: Box): string {
  return BOX_LABELS[box];
}

/** The box a path segment names; anything else is the Inbox. */
export function boxOf(value: string | undefined): Box {
  return BOXES.find((b) => b === value) ?? 'inbox';
}

export function chipLabel(chip: ChipFilter): string {
  return { inbox: 'Inbox', updates: 'Updates' }[chip];
}

/** Where a chip puts a thread, as words: "in the Inbox", "under Updates". */
export function chipWhere(chip: ChipFilter): string {
  return chip === 'updates' ? 'under Updates' : 'in the Inbox';
}

/** The Updates row's line: who wrote the newest Updates, each once ("PostNL, Bol.com, De Rozenhoek"). */
export function updatesSenders(threads: readonly Pick<ThreadRow, 'who'>[]): string {
  return [...new Set(threads.map((t) => t.who.trim()).filter(Boolean))].join(', ');
}

/** The Updates row's count: "12 new", or nothing when every Update is read. */
export function updatesNew(unread: number): string {
  return unread > 0 ? `${unread} new` : '';
}

/** A box as a list: which box, and for the Inbox whether it is the Inbox itself or its Updates. */
export interface BoxView {
  kind: 'box';
  box: Box;
  chip: ChipFilter;
}

/** The list a `/mail/<segment>` path names: `updates` is the Inbox's Updates, anything else a box (the Inbox without Updates). */
export function boxView(segment: string | undefined): BoxView {
  return segment === 'updates' ? { kind: 'box', box: 'inbox', chip: 'updates' } : { kind: 'box', box: boxOf(segment), chip: 'inbox' };
}

/** Whether a list is the Inbox's Updates. */
export function isUpdates(view: { kind: 'box'; box: Box; chip: ChipFilter } | { kind: 'folder' }): boolean {
  return view.kind === 'box' && view.box === 'inbox' && view.chip === 'updates';
}

/** What a box's list is called: the box, or Updates. */
export function boxViewLabel(view: { box: Box; chip?: ChipFilter }): string {
  return view.box === 'inbox' && view.chip === 'updates' ? 'Updates' : boxLabel(view.box);
}

/** The path of a box's list: `/mail/<box>`, or `/mail/updates`. */
export function boxPath(view: { box: Box; chip?: ChipFilter }): string {
  return view.box === 'inbox' && view.chip === 'updates' ? '/mail/updates' : `/mail/${view.box}`;
}

/** What the end of a list says: the box's own finish, or a folder's. */
export function listEnd(where: { kind: 'box'; box: Box; chip: ChipFilter } | { kind: 'folder' }, empty: boolean): { title: string; detail: string } {
  const detail = 'Mail stays at your provider; Harbour keeps an index.';
  if (where.kind === 'folder') return { title: empty ? 'Nothing in this folder' : 'That’s everything in this folder', detail };
  if (where.box !== 'inbox') return { title: empty ? `Nothing in ${boxLabel(where.box)}` : `That’s everything in ${boxLabel(where.box)}`, detail };
  if (where.chip === 'inbox') return { title: empty ? 'Your Inbox is empty' : 'That’s everything in your Inbox', detail };
  return { title: empty ? 'Nothing under Updates' : 'That’s everything under Updates', detail: 'Rules decide what goes here; you can change them under Rules.' };
}

/** The folders a thread of `account` can move to: Archive first, then the account's own folders by path; the Inbox, Sent, Drafts, Spam and Trash have their own actions. */
export function moveTargets(folders: readonly MailFolder[], account: string): MailFolder[] {
  const mine = folders.filter((f) => f.account === account);
  const archive = mine.filter((f) => f.role === 'archive');
  const own = mine.filter((f) => f.role === '').sort((a, b) => a.path.localeCompare(b.path));
  return [...archive, ...own];
}

/**
 * Whether "Move to Home mailbox" is offered for a thread: there is a Home mailbox, the thread is not in it already,
 * and it has mail outside Sent, Drafts, Trash and Spam (those stay where they are). The server checks the same.
 */
export function canMoveHome(row: Pick<ThreadRow, 'home' | 'folders'>, accounts: readonly Pick<MailAccount, 'home'>[]): boolean {
  if (row.home || !accounts.some((a) => a.home)) return false;
  const stays = ['sent', 'drafts', 'trash', 'junk'];
  return row.folders.length === 0 || row.folders.some((role) => !stays.includes(role));
}

/** The name a folder row shows: "Inbox" for the Inbox, else the provider's name. */
export function folderLabel(folder: Pick<MailFolder, 'role' | 'name'>): string {
  return folder.role === 'inbox' ? 'Inbox' : folder.name;
}

/** The path of a thread opened from a box (the Inbox's Updates included) or a folder. */
export function threadPath(view: { kind: 'box'; box: Box; chip?: ChipFilter } | { kind: 'folder'; folder: string }, thread: string): string {
  return view.kind === 'box' ? `${boxPath(view)}/${thread}` : `/mail/folders/${view.folder}/${thread}`;
}
