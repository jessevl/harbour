/**
 * @file richText.ts
 * @description The compose set of a written mail on the client: the editor's node shapes (paragraphs, one heading, bulleted and numbered lists nested up to four levels, quotes and pictures; bold, italic, underline, strikethrough and links inside them), the model both directions go through (spans, blocks, list items with the lists under them), the link rule (`composeHref`) and white-space trimming. Reading HTML and plain text into the model is richRead.ts; writing it out is richOut.ts. The Go twin is backend/internal/sanitize/compose.go; both pass shared/compose-vectors.json. Nothing here knows Slate; the editor declares these shapes as its own.
 * Used by: richRead.ts, richOut.ts, the compose editor and its paste handling.
 */

/** The alignment of a paragraph or the heading; '' is the start of the line. */
export type Align = '' | 'center' | 'right';

/** Text smaller or larger than the normal size ('' is the normal one). */
export type TextSize = '' | 'small' | 'large';

export interface RichText {
  text: string;
  bold?: true;
  italic?: true;
  underline?: true;
  strike?: true;
  /** A text colour as "#rrggbb"; absent is automatic (the reader's own). */
  color?: string;
  /** A highlight as "#rrggbb". */
  bg?: string;
  size?: 'small' | 'large';
}

export interface LinkElement {
  type: 'link';
  url: string;
  children: RichText[];
}

export type RichInline = RichText | LinkElement;

export interface ParagraphElement {
  type: 'paragraph';
  align?: 'center' | 'right';
  children: RichInline[];
}

/** The one heading (h3 in the HTML). */
export interface HeadingElement {
  type: 'heading';
  align?: 'center' | 'right';
  children: RichInline[];
}

/** A horizontal line: a block of its own and a void unit, like a picture. */
export interface RuleElement {
  type: 'rule';
  children: [RichText];
}

/** An item of a list; `depth` (0 to 3, absent is 0) is how far it is nested, so the editor keeps a list flat, and `list` is the kind of the nested list it opens when that is not the kind of the list around it. */
export interface ListItemElement {
  type: 'list-item';
  depth?: number;
  list?: 'bulleted-list' | 'numbered-list';
  children: RichInline[];
}

export interface ListElement {
  type: 'bulleted-list' | 'numbered-list';
  children: ListItemElement[];
}

export interface QuoteElement {
  type: 'quote';
  children: RichBlock[];
}

/** How wide a picture is shown: 200 px, 400 px, or the width of the mail. */
/** `natural` is the picture's own size, never stretched (a small picture stays small). */
export type PictureSize = 'small' | 'medium' | 'full' | 'natural';

/** A picture in the text, a block of its own the editor treats as one void unit. `cid` is the id of the draft's inline attachment that holds it, `alt` its name. */
export interface ImageElement {
  type: 'image';
  cid: string;
  alt: string;
  size: PictureSize;
  children: [RichText];
}

export type RichBlock = ParagraphElement | HeadingElement | ListElement | QuoteElement | ImageElement | RuleElement;
export type RichElement = RichBlock | ListItemElement | LinkElement;

/** A list may nest this many levels (the first counts). */
export const MAX_LIST_LEVELS = 4;

/** A run of text with the same marks; "\n" is a line break. */
export interface Span {
  text: string;
  bold: boolean;
  italic: boolean;
  underline: boolean;
  strike: boolean;
  href: string;
  color: string;
  bg: string;
  size: TextSize;
}

/** A list item: its line, and the lists nested under it. */
export interface Item {
  spans: Span[];
  lists: ListBlock[];
}

export interface ListBlock {
  kind: 'ul' | 'ol';
  items: Item[];
}

export type Block = { kind: 'p'; spans: Span[]; align: Align } | { kind: 'h'; spans: Span[]; align: Align } | { kind: 'hr' } | ListBlock | { kind: 'quote'; children: Block[] } | { kind: 'img'; cid: string; alt: string; size: PictureSize };

const CID = /^[A-Za-z0-9._@~+=-]{1,128}$/;

/** The Content-ID a picture's src of "cid:..." names, '' for any other src (a remote or data picture is never written into a mail). */
export function composeCid(src: string): string {
  const s = src.trim();
  if (s.length < 5 || s.slice(0, 4).toLowerCase() !== 'cid:') return '';
  const id = s.slice(4).trim().replace(/^<|>$/g, '');
  return CID.test(id) ? id : '';
}

/** A picture's name as one clean line of at most 120 characters. */
export function composeAlt(raw: string): string {
  // eslint-disable-next-line no-control-regex
  const s = raw.replace(/[\u0000-\u001f\u007f\u2028\u2029]/g, ' ').split(/\s+/).filter(Boolean).join(' ');
  return Array.from(s).slice(0, 120).join('');
}

/** The size a width means: none or over 560 px is full, up to 280 small, the rest medium. */
export function pictureSizeOf(width: number | null): PictureSize {
  if (width === null || !(width > 0) || width > 560) return 'full';
  return width <= 280 ? 'small' : 'medium';
}

const FORMAT = /\p{Cf}/u;
const DEFANG = /(?:java|vb)script:|data:text/i;

/** The whitespace, control and format characters browsers ignore inside a URL. */
function cleanRaw(s: string): string {
  let out = '';
  for (const ch of s) {
    const code = ch.codePointAt(0) ?? 0;
    if (code > 0x20 && code !== 0x7f && !FORMAT.test(ch)) out += ch;
  }
  return out;
}

/** The address a link keeps, or '' when a written mail may not carry it (only http, https, mailto and tel). */
export function composeHref(raw: string): string {
  const href = cleanRaw(raw);
  if (DEFANG.test(href)) return '';
  const m = /^([a-zA-Z][a-zA-Z0-9+.-]*):(.*)$/s.exec(href);
  if (!m?.[1]) return '';
  const scheme = m[1].toLowerCase();
  const rest = m[2] ?? '';
  if (scheme === 'http' || scheme === 'https') return /^\/\/[^/?#]+/.test(rest) ? href : '';
  if (scheme === 'mailto' || scheme === 'tel') return rest !== '' ? href : '';
  return '';
}

/** The marks of text with none. */
export const PLAIN = { bold: false, italic: false, underline: false, strike: false, href: '', color: '', bg: '', size: '' } as const;

function sameMarks(a: Span, b: Span): boolean {
  return a.bold === b.bold && a.italic === b.italic && a.underline === b.underline && a.strike === b.strike && a.href === b.href && a.color === b.color && a.bg === b.bg && a.size === b.size;
}

function pushSpan(out: Span[], s: Span): void {
  const last = out[out.length - 1];
  if (last && sameMarks(last, s)) last.text += s.text;
  else out.push({ ...s });
}

/** Drops one space before a line break or the end: from the text being built, else from the last span. */
function trimTrailingSpace(out: Span[], built: { t: string } | null): void {
  if (built && built.t.length > 0) {
    if (built.t.endsWith(' ')) built.t = built.t.slice(0, -1);
    return;
  }
  const last = out[out.length - 1];
  if (last?.text.endsWith(' ')) {
    last.text = last.text.slice(0, -1);
    if (last.text === '') out.pop();
  }
}

/** White space as a browser shows it: none at the start or end of a line or after another space, one trailing line break dropped, empty spans removed and neighbours with the same marks merged. */
export function trimSpans(input: readonly Span[]): Span[] {
  const out: Span[] = [];
  let lastSpace = true;
  for (const s of input) {
    const built = { t: '' };
    for (const ch of s.text) {
      if (ch === ' ' && lastSpace) continue;
      if (ch === '\n') {
        trimTrailingSpace(out, built);
        built.t += ch;
        lastSpace = true;
      } else {
        built.t += ch;
        lastSpace = ch === ' ';
      }
    }
    if (built.t.length > 0) pushSpan(out, { ...s, text: built.t });
  }
  trimTrailingSpace(out, null);
  const last = out[out.length - 1];
  if (last?.text.endsWith('\n')) {
    last.text = last.text.slice(0, -1);
    if (last.text === '') out.pop();
  }
  return out;
}
