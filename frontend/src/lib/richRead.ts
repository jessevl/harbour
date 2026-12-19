/**
 * @file richRead.ts
 * @description Reading into the compose model: HTML (a paste, a saved draft, the quoted original of a reply) with everything outside the compose set dropped, pictures kept only when they are a cid: part of the mail (remote and data pictures dropped), headings of any level read as the one heading, u and ins as underline, s, strike and del as strikethrough, and lists kept nested to four levels (deeper ones are flattened into the fourth); and plain text (a paste of text: "> " runs as quotes, "- " and "1. " runs as lists, bare addresses as links). The Go twin is backend/internal/sanitize/compose.go; both pass shared/compose-vectors.json.
 * Used by: richOut.ts (the editor's opening and pasting).
 */
import { alignOf, styledMarks } from './richStyle';
import { composeAlt, composeCid, composeHref, MAX_LIST_LEVELS, PLAIN, pictureSizeOf, trimSpans, type Align, type Block, type Item, type ListBlock, type Span, type TextSize } from './richText';

interface Marks {
  bold: boolean;
  italic: boolean;
  underline: boolean;
  strike: boolean;
  pre: boolean;
  href: string;
  color: string;
  bg: string;
  size: TextSize;
}

const NO_MARKS: Marks = { ...PLAIN, pre: false };
const MAX_DEPTH = 200;

/** Removed with their content: the reading policy's dropped elements, and styles, the head, buttons and images. */
const DROP = new Set(
  'script iframe frame frameset object embed applet portal noscript template svg math title textarea select option optgroup input datalist audio video source track canvas meta link base noembed noframes xmp plaintext area param bgsound dialog slot listing keygen isindex menu output progress meter style head button picture'.split(' '),
);

/** End the paragraph before and after them. */
const BLOCKS = new Set(
  'p div h1 h2 h3 h4 h5 h6 li dl dt dd table thead tbody tfoot tr caption pre hr section article header footer main nav aside address center figure figcaption details summary fieldset legend form'.split(' '),
);

const HEADINGS = new Set(['h1', 'h2', 'h3', 'h4', 'h5', 'h6']);
const HIDDEN = /display\s*:\s*none/i;
const SPACE = /[ \t\n\r\f]+/g;

const span = (text: string, m: Marks): Span => ({ text, bold: m.bold, italic: m.italic, underline: m.underline, strike: m.strike, href: m.href, color: m.color, bg: m.bg, size: m.size });

/** The width a picture asks for in px: its style, else its width attribute; null when it has none (or a percentage). */
function pictureWidth(el: Element): number | null {
  const m = /(?:^|[;\s])width\s*:\s*(\d+(?:\.\d+)?)\s*(px|%)?/i.exec(el.getAttribute('style') ?? '');
  if (m?.[1] && m[2] !== '%') return Number(m[1]);
  const w = Number.parseFloat((el.getAttribute('width') ?? '').replace(/px$/, ''));
  return Number.isFinite(w) ? w : null;
}

class Builder {
  blocks: Block[] = [];
  run: Span[] = [];
  /** The alignment of the block being read, which the paragraphs made from it take. */
  align: Align = '';

  /** `level` is how deep in lists this builder reads (a list read here is level + 1). */
  constructor(readonly level = 0) {}

  flush(kind: 'p' | 'h' = 'p'): void {
    const spans = trimSpans(this.run);
    this.run = [];
    if (spans.length > 0) this.blocks.push({ kind, spans, align: this.align });
  }

  children(n: Node, m: Marks, depth: number): void {
    if (depth > MAX_DEPTH) return;
    for (const c of Array.from(n.childNodes)) this.node(c, m, depth + 1);
  }

  text(input: string, m: Marks): void {
    // The zero-width marks an editor (Slate among them) leaves in empty lines are not text.
    const raw = input.replace(/\uFEFF/g, '');
    const s = m.pre ? raw.replace(/\r\n?/g, '\n').replace(/[\t\f]/g, ' ') : raw.replace(SPACE, ' ');
    if (s !== '') this.run.push(span(s, m));
  }

  node(n: Node, input: Marks, depth: number): void {
    let m = input;
    if (n.nodeType === 3) {
      this.text(n.nodeValue ?? '', m);
      return;
    }
    if (n.nodeType === 9 || n.nodeType === 11) {
      this.children(n, m, depth);
      return;
    }
    if (n.nodeType !== 1) return;
    const el = n as Element;
    const tag = el.localName.toLowerCase();
    if (DROP.has(tag) || HIDDEN.test(el.getAttribute('style') ?? '') || el.hasAttribute('hidden')) return;
    m = styledMarks(el, tag, m);
    switch (tag) {
      case 'br':
        this.run.push(span('\n', m));
        return;
      case 'hr':
        this.flush();
        this.blocks.push({ kind: 'hr' });
        return;
      case 'img': {
        const cid = composeCid(el.getAttribute('src') ?? '');
        if (cid) {
          this.flush();
          this.blocks.push({ kind: 'img', cid, alt: composeAlt(el.getAttribute('alt') ?? ''), size: /(?:^|[;\s])width\s*:\s*auto\b/i.test(el.getAttribute('style') ?? '') ? 'natural' : pictureSizeOf(pictureWidth(el)) });
        }
        return;
      }
      case 'b':
      case 'strong':
        this.children(n, { ...m, bold: true }, depth);
        return;
      case 'i':
      case 'em':
        this.children(n, { ...m, italic: true }, depth);
        return;
      case 'u':
      case 'ins':
        this.children(n, { ...m, underline: true }, depth);
        return;
      case 's':
      case 'strike':
      case 'del':
        this.children(n, { ...m, strike: true }, depth);
        return;
      case 'a': {
        const href = composeHref(el.getAttribute('href') ?? '');
        this.children(n, href ? { ...m, href } : m, depth);
        return;
      }
      case 'td':
      case 'th':
        this.run.push(span(' ', NO_MARKS));
        this.children(n, m, depth);
        this.run.push(span(' ', NO_MARKS));
        return;
      case 'blockquote': {
        this.flush();
        const inner = new Builder(this.level);
        inner.children(n, NO_MARKS, depth);
        inner.flush();
        if (inner.blocks.length > 0) this.blocks.push({ kind: 'quote', children: inner.blocks });
        return;
      }
      case 'ul':
      case 'ol': {
        this.flush();
        const items = listItems(n, depth, this.level + 1);
        if (items.length > 0) this.blocks.push({ kind: tag, items });
        return;
      }
      default:
        if (!BLOCKS.has(tag)) {
          this.children(n, m, depth);
          return;
        }
        this.flush();
        {
          const before = this.blocks.length;
          // A block starts its marks again, but its colours and size are inherited, and so is the alignment of the block around it.
          const outer = this.align;
          const asked = alignOf(el, tag);
          if (asked !== null) this.align = asked;
          this.children(n, { ...NO_MARKS, pre: m.pre || tag === 'pre', color: m.color, bg: m.bg, size: m.size }, depth);
          const heading = HEADINGS.has(tag);
          this.flush(heading ? 'h' : 'p');
          if (this.blocks.length === before && (tag === 'p' || tag === 'div' || heading)) this.blocks.push({ kind: heading ? 'h' : 'p', spans: [], align: this.align });
          this.align = outer;
        }
    }
  }
}

/**
 * A list's items at `level` (the first list is 1): each li is one (its paragraphs joined by line breaks), a list inside an item is nested under it, and an empty li is an empty item. Lists below the fourth level are flattened into it as items of the same list.
 */
function listItems(n: Node, depth: number, level: number): Item[] {
  const items: Item[] = [];
  for (const c of Array.from(n.childNodes)) {
    if (c.nodeType === 3 && (c.nodeValue ?? '').trim() === '') continue;
    const sub = new Builder(level);
    const isItem = c.nodeType === 1 && (c as Element).localName.toLowerCase() === 'li';
    if (isItem) sub.children(c, NO_MARKS, depth + 1);
    else sub.node(c, NO_MARKS, depth + 1);
    sub.flush();
    if (sub.blocks.length === 0) {
      if (isItem) items.push({ spans: [], lists: [] });
      continue;
    }
    let cur: Item | null = null;
    const push = () => {
      if (cur) items.push(cur);
      cur = null;
    };
    const add = (blocks: readonly Block[]) => {
      for (const b of blocks) {
        if (b.kind === 'img' || b.kind === 'hr') continue;
        if (b.kind === 'p' || b.kind === 'h') {
          if (cur && cur.lists.length > 0) push();
          if (cur) cur.spans.push(span('\n', NO_MARKS), ...b.spans);
          else cur = { spans: [...b.spans], lists: [] };
        } else if (b.kind === 'quote') {
          add(b.children);
        } else if (level >= MAX_LIST_LEVELS) {
          push();
          items.push(...b.items);
        } else if (cur) {
          cur.lists.push(b);
        } else if (!isItem && items.length > 0) {
          items[items.length - 1]?.lists.push(b);
        } else {
          cur = { spans: [], lists: [b] };
        }
      }
    };
    add(sub.blocks);
    push();
  }
  return items;
}

/** HTML read into the model; anything outside the compose set is dropped. Needs a DOM (the browser, or jsdom in tests). */
export function htmlToModel(html: string): Block[] {
  const doc = new DOMParser().parseFromString(html, 'text/html');
  const b = new Builder();
  b.children(doc, NO_MARKS, 0);
  b.flush();
  return b.blocks;
}

const BULLET = /^[-*•] (.*)$/;
const NUMBERED = /^\d{1,3}[.)] (.*)$/;
const BARE_URL = /https?:\/\/[^\t\n\f\r <>"]+/g;
const TRAIL = ".,;:!?)]}'";

/** One line of text with its bare http(s) addresses as links, trailing punctuation left outside. */
function linkified(raw: string): Span[] {
  const line = raw.replace(/[ \t]+/g, ' ').trim();
  const out: Span[] = [];
  let last = 0;
  for (const m of line.matchAll(BARE_URL)) {
    let url = m[0];
    while (url !== '' && TRAIL.includes(url.charAt(url.length - 1))) url = url.slice(0, -1);
    if (composeHref(url) !== url) continue;
    const at = m.index;
    if (at > last) out.push(span(line.slice(last, at), NO_MARKS));
    out.push(span(url, { ...NO_MARKS, href: url }));
    last = at + url.length;
  }
  if (last < line.length) out.push(span(line.slice(last), NO_MARKS));
  return out;
}

function textBlocks(lines: readonly string[]): Block[] {
  const out: Block[] = [];
  let i = 0;
  while (i < lines.length) {
    const l = lines[i] ?? '';
    if (l.startsWith('>')) {
      const inner: string[] = [];
      for (; i < lines.length && (lines[i] ?? '').startsWith('>'); i++) inner.push((lines[i] ?? '').slice(1).replace(/^ /, ''));
      out.push({ kind: 'quote', children: textBlocks(inner) });
    } else if (BULLET.test(l) || NUMBERED.test(l)) {
      const re = BULLET.test(l) ? BULLET : NUMBERED;
      const items: Item[] = [];
      for (; i < lines.length && re.test(lines[i] ?? ''); i++) items.push({ spans: linkified(re.exec(lines[i] ?? '')?.[1] ?? ''), lists: [] });
      const list: ListBlock = { kind: re === BULLET ? 'ul' : 'ol', items };
      out.push(list);
    } else {
      out.push({ kind: 'p', spans: linkified(l), align: '' });
      i++;
    }
  }
  return out;
}

/** Plain text read into the model. */
export function textToModel(text: string): Block[] {
  return textBlocks(text.replace(/\r\n?/g, '\n').split('\n'));
}
