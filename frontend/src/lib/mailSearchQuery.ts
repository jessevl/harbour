/**
 * @file mailSearchQuery.ts
 * @description What the mail search field means: typed among the words, `from:zoe@school.example` (or `from:"Juf Marieke"`), `to:`, `has:attachment`, `after:2026-11-01` and `before:` (a day; `2026/11/01` too), `in:` (inbox, sent, archive, drafts, spam, trash, snoozed, or a folder's name, quoted when it has spaces), `is:unread` and `is:starred` become filters and leave the words. The filters of `/mail/search` come from its URL, the request to `GET /api/mail/search` is made from the words and the filters, a saved search is kept as the text that would be typed for it (`queryText`), and `describeSearch` says what is searched for in words. A pure module, so the field, the filter bar, the pinned searches and the route agree.
 * Used by: MailSearchBox, SearchFilters, SearchResults, PinnedSearches, the palette, mailApi and the `/mail/search` route.
 */
export interface MailFilters {
  from: string;
  /** In To or Cc. */
  to: string;
  has: boolean;
  /** A day (YYYY-MM-DD): received on it or later. */
  after: string;
  /** A day (YYYY-MM-DD): received before it. */
  before: string;
  /** A folder's role (inbox, spam, …) or name. */
  in: string;
  unread: boolean;
  starred: boolean;
  account: string;
}

/** The filters that can be typed in the field (the account is chosen, not typed). */
export type TypedFilters = Omit<MailFilters, 'account'>;

export const NO_FILTERS: MailFilters = { from: '', to: '', has: false, after: '', before: '', in: '', unread: false, starred: false, account: '' };
const NO_TYPED: TypedFilters = { from: '', to: '', has: false, after: '', before: '', in: '', unread: false, starred: false };

/** A typed day as YYYY-MM-DD, or '' when it is not one. */
export function readDay(text: string): string {
  const m = /^(\d{4})[-/](\d{1,2})[-/](\d{1,2})$/.exec(text.trim());
  if (!m) return '';
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const date = new Date(Date.UTC(y, mo - 1, d));
  if (date.getUTCFullYear() !== y || date.getUTCMonth() !== mo - 1 || date.getUTCDate() !== d) return '';
  return `${m[1]}-${String(mo).padStart(2, '0')}-${String(d).padStart(2, '0')}`;
}

const unquote = (value: string): string => value.replace(/^"|"$/g, '').trim();

/** The words and the filters that typed text holds. A filter word that says nothing (`from:`, `has:photo`, `after:soon`) stays a word. */
export function parseSearchInput(text: string): { q: string } & TypedFilters {
  const out: TypedFilters = { ...NO_TYPED };
  const words: string[] = [];
  const tokens = text.match(/(?:[^\s"]+|"[^"]*")+/g) ?? [];
  for (const token of tokens) {
    const lower = token.toLowerCase();
    const colon = token.indexOf(':');
    const key = colon > 0 ? lower.slice(0, colon) : '';
    const value = colon > 0 ? unquote(token.slice(colon + 1)) : '';
    if (lower === 'has:attachment') out.has = true;
    else if (lower === 'is:unread') out.unread = true;
    else if (lower === 'is:starred') out.starred = true;
    else if ((key === 'from' || key === 'to' || key === 'in') && value) out[key] = value;
    else if ((key === 'after' || key === 'before') && readDay(value)) out[key] = readDay(value);
    else words.push(token);
  }
  return { q: words.join(' '), ...out };
}

/** Typed filters on top of the ones already set; a typed filter wins, and the account stays. */
export function mergeFilters(current: MailFilters, typed: TypedFilters): MailFilters {
  return {
    from: typed.from || current.from,
    to: typed.to || current.to,
    has: typed.has || current.has,
    after: typed.after || current.after,
    before: typed.before || current.before,
    in: typed.in || current.in,
    unread: typed.unread || current.unread,
    starred: typed.starred || current.starred,
    account: current.account,
  };
}

export interface MailSearchParams {
  q: string;
  from?: string;
  to?: string;
  has?: 'attachment';
  after?: string;
  before?: string;
  in?: string;
  is?: string;
  account?: string;
}

const isWords = (f: MailFilters): string => [f.unread ? 'unread' : '', f.starred ? 'starred' : ''].filter(Boolean).join(',');

/** The route's search params for words and filters; unset filters are left out of the URL. */
export function searchParams(q: string, f: MailFilters): MailSearchParams {
  const is = isWords(f);
  return {
    q,
    ...(f.from ? { from: f.from } : {}),
    ...(f.to ? { to: f.to } : {}),
    ...(f.has ? { has: 'attachment' as const } : {}),
    ...(f.after ? { after: f.after } : {}),
    ...(f.before ? { before: f.before } : {}),
    ...(f.in ? { in: f.in } : {}),
    ...(is ? { is } : {}),
    ...(f.account ? { account: f.account } : {}),
  };
}

/** The query of `GET /api/mail/search`: the route's params and a limit. */
export function apiQuery(q: string, f: MailFilters, limit = 30): Record<string, string | number> {
  return { ...searchParams(q, f), limit };
}

/** The router reads a value that looks like JSON as JSON: an address of only digits arrives as a number. */
const text = (value: unknown): string => (typeof value === 'number' ? String(value) : typeof value === 'string' ? value.trim() : '');

/** What the route reads from its URL. */
export function filtersFromSearch(search: Record<string, unknown>): MailFilters {
  const is = text(search.is).split(',');
  return {
    from: text(search.from),
    to: text(search.to),
    has: search.has === 'attachment',
    after: readDay(text(search.after)),
    before: readDay(text(search.before)),
    in: text(search.in),
    unread: is.includes('unread'),
    starred: is.includes('starred'),
    account: typeof search.account === 'string' ? search.account : '',
  };
}

/** True when the words and filters ask for nothing. */
export function isEmptySearch(q: string, f: MailFilters): boolean {
  return q.trim() === '' && f.from === '' && f.to === '' && !f.has && f.after === '' && f.before === '' && f.in === '' && !f.unread && !f.starred;
}

const quoted = (value: string): string => (/\s/.test(value) ? `"${value}"` : value);

/** The text that, typed in the field, makes this search (the account aside): what a saved search keeps. */
export function queryText(q: string, f: MailFilters): string {
  return [
    q.trim(),
    f.from ? `from:${quoted(f.from)}` : '',
    f.to ? `to:${quoted(f.to)}` : '',
    f.has ? 'has:attachment' : '',
    f.after ? `after:${f.after}` : '',
    f.before ? `before:${f.before}` : '',
    f.in ? `in:${quoted(f.in)}` : '',
    f.unread ? 'is:unread' : '',
    f.starred ? 'is:starred' : '',
  ]
    .filter(Boolean)
    .join(' ');
}

/** A saved search's text and account back as words and filters. */
export function savedSearchParams(query: string, account: string): MailSearchParams {
  const { q, ...typed } = parseSearchInput(query);
  return searchParams(q, { ...typed, account });
}

/** "“trip” from zoe@school.example, unread, after 1 Nov 2026": what is searched for, in words. */
export function describeSearch(q: string, f: MailFilters, day: (iso: string) => string = (iso) => iso): string {
  return [
    q ? `“${q}”` : '',
    f.from ? `mail from ${f.from}` : '',
    f.to ? `mail to ${f.to}` : '',
    f.has ? 'with an attachment' : '',
    f.in ? `in ${f.in}` : '',
    f.unread ? 'unread' : '',
    f.starred ? 'starred' : '',
    f.after ? `from ${day(f.after)}` : '',
    f.before ? `before ${day(f.before)}` : '',
  ]
    .filter(Boolean)
    .join(', ');
}

/** How many filters are on (the number on the Filters button). */
export function filterCount(f: MailFilters): number {
  return [f.from, f.to, f.in, f.after, f.before, f.account].filter(Boolean).length + [f.has, f.unread, f.starred].filter(Boolean).length;
}
