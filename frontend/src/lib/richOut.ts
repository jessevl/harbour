/**
 * @file richOut.ts
 * @description The compose model out and the editor's nodes in and out: the canonical HTML of a written mail (p, br, strong, em, u, s, h3, a href, ul, ol, li, blockquote, and a picture as <p><img src="cid:…"> and nothing else; lists nested inside li up to four levels), the plain text that goes beside it (a heading as its line, lists as "- " and "1. " with nested items indented two spaces a level, underline and strikethrough dropped, a link as its words followed by <address>, quotes with "> ", a picture as "[picture: name]", a "--" line as the signature separator "-- "), and the conversions between the model and the editor's nodes (which keep a list flat, an item carrying its depth). `bodyOf` is what the editor hands the store on every change; `nodesOfHtml` and `nodesOfText` are what it opens and pastes. Mirrors backend/internal/sanitize/compose_render.go; both pass shared/compose-vectors.json.
 * Used by: the compose editor, its paste handling and the Vitest vectors.
 */
import { htmlToModel, textToModel } from './richRead';
import { MAX_LIST_LEVELS, PLAIN, trimSpans, type Block, type Item, type ListBlock, type ListItemElement, type RichBlock, type RichInline, type Align, type PictureSize, type RichText, type Span, type TextSize } from './richText';

const ESCAPES: Record<string, string> = { '&': '&amp;', '<': '&lt;', '>': '&gt;', "'": '&#39;', '"': '&#34;' };
const esc = (s: string): string => s.replace(/[&<>'"]/g, (c) => ESCAPES[c] ?? c);

/** Consecutive spans that share a link, in order. */
function byLink(spans: readonly Span[]): Array<{ href: string; spans: Span[] }> {
  const groups: Array<{ href: string; spans: Span[] }> = [];
  for (const s of spans) {
    const last = groups[groups.length - 1];
    if (last && last.href === s.href) last.spans.push(s);
    else groups.push({ href: s.href, spans: [s] });
  }
  return groups;
}

/** The inline style of a coloured, highlighted or sized run, '' when it has none. */
function spanStyle(s: Span): string {
  return [s.color && `color:${s.color}`, s.bg && `background-color:${s.bg}`, s.size && `font-size:${s.size}`].filter(Boolean).join(';');
}

const alignAttr = (align: Align): string => (align ? ` style="text-align:${align}"` : '');

function inlineHtml(spans: readonly Span[]): string {
  let out = '';
  let text = '';
  for (const g of byLink(spans)) {
    if (g.href) out += `<a href="${esc(g.href)}">`;
    for (const s of g.spans) {
      let t = esc(s.text).replace(/\n/g, '<br>');
      const style = spanStyle(s);
      if (style) t = `<span style="${style}">${t}</span>`;
      if (s.strike) t = `<s>${t}</s>`;
      if (s.underline) t = `<u>${t}</u>`;
      if (s.italic) t = `<em>${t}</em>`;
      if (s.bold) t = `<strong>${t}</strong>`;
      out += t;
      text += s.text;
    }
    if (g.href) out += '</a>';
  }
  // An empty line is <br>; a line break at the end gets a second one so it shows (and reads back) as an empty last line.
  if (text === '' || text.endsWith('\n')) out += '<br>';
  return out;
}

function listHtml(l: ListBlock): string {
  const items = l.items.map((it) => `<li>${it.spans.length === 0 && it.lists.length > 0 ? '' : inlineHtml(it.spans)}${it.lists.map(listHtml).join('')}</li>`);
  return `<${l.kind}>${items.join('')}</${l.kind}>`;
}

/** A picture as a paragraph of its own: small and medium are 200 and 400 px wide, natural is the picture's own size, full is the width of the mail, none is ever wider than the window it is read in. */
function pictureHtml(b: { cid: string; alt: string; size: PictureSize }): string {
  const width = b.size === 'small' ? ' width="200"' : b.size === 'medium' ? ' width="400"' : '';
  const style = `${b.size === 'full' ? 'width:100%;' : b.size === 'natural' ? 'width:auto;' : ''}max-width:100%;height:auto`;
  return `<p><img src="cid:${b.cid}" alt="${esc(b.alt)}"${width} style="${style}"></p>`;
}

/** What the plain text says where a picture is. */
const pictureLine = (alt: string): string => (alt === '' ? '[picture]' : `[picture: ${alt}]`);

/** The model as canonical HTML. */
export function modelHtml(blocks: readonly Block[]): string {
  return blocks
    .map((b) => {
      if (b.kind === 'p') return `<p${alignAttr(b.align)}>${inlineHtml(b.spans)}</p>`;
      if (b.kind === 'h') return `<h3${alignAttr(b.align)}>${inlineHtml(b.spans)}</h3>`;
      if (b.kind === 'hr') return '<hr>';
      if (b.kind === 'quote') return `<blockquote>${modelHtml(b.children)}</blockquote>`;
      if (b.kind === 'img') return pictureHtml(b);
      return listHtml(b);
    })
    .join('');
}

function inlineText(spans: readonly Span[]): string {
  return byLink(spans)
    .map((g) => {
      const words = g.spans.map((s) => s.text).join('');
      if (!g.href) return words;
      const shown = g.href.replace(/^mailto:/, '').replace(/^tel:/, '');
      return words.trim() === '' || words === g.href || words === shown ? shown : `${words} <${shown}>`;
    })
    .join('');
}

/** A list as lines: nested items are indented two spaces a level, and numbering starts again in each list. */
function listLines(l: ListBlock, indent: string, lines: string[]): void {
  l.items.forEach((it, i) => {
    const prefix = l.kind === 'ol' ? `${i + 1}. ` : '- ';
    inlineText(it.spans)
      .split('\n')
      .forEach((line, k) => lines.push(indent + (k === 0 ? prefix : ' '.repeat(prefix.length)) + line));
    for (const sub of it.lists) listLines(sub, indent + '  ', lines);
  });
}

function textLines(blocks: readonly Block[]): string[] {
  const lines: string[] = [];
  for (const b of blocks) {
    if (b.kind === 'p' || b.kind === 'h') lines.push(...inlineText(b.spans).split('\n'));
    else if (b.kind === 'img') lines.push(pictureLine(b.alt));
    else if (b.kind === 'hr') lines.push('---');
    else if (b.kind === 'quote') for (const l of textLines(b.children)) lines.push(l.trimEnd() === '' ? '>' : `> ${l}`);
    else listLines(b, '', lines);
  }
  return lines;
}

/** The model as the plain text of a sent mail. */
export function modelText(blocks: readonly Block[]): string {
  const lines = textLines(blocks).map((l) => {
    const t = l.replace(/[ \t]+$/, '');
    return t === '--' ? '-- ' : t;
  });
  return lines.join('\n').replace(/\n+$/, '');
}

const leaf = (s: Span): RichText => ({
  text: s.text,
  ...(s.bold ? { bold: true as const } : {}),
  ...(s.italic ? { italic: true as const } : {}),
  ...(s.underline ? { underline: true as const } : {}),
  ...(s.strike ? { strike: true as const } : {}),
  ...(s.color ? { color: s.color } : {}),
  ...(s.bg ? { bg: s.bg } : {}),
  ...(s.size === 'small' || s.size === 'large' ? { size: s.size } : {}),
});

/** Inline nodes the editor accepts: texts at both ends and between links, never an empty list. */
function inlinesOf(spans: readonly Span[]): RichInline[] {
  const out: RichInline[] = [];
  for (const g of byLink(spans)) {
    if (g.href) {
      if (out.length === 0 || 'type' in (out[out.length - 1] ?? {})) out.push({ text: '' });
      out.push({ type: 'link', url: g.href, children: g.spans.map(leaf) });
    } else out.push(...g.spans.map(leaf));
  }
  const last = out[out.length - 1];
  if (!last || 'type' in last) out.push({ text: '' });
  return out;
}

/** A list as the editor's items, nested ones following their parent with one more of depth. */
function itemNodes(items: readonly Item[], depth: number, top: 'ul' | 'ol', kind: 'ul' | 'ol', out: ListItemElement[]): void {
  items.forEach((it, i) => {
    // The first item of a nested list of another kind than the list around it carries that kind.
    const list = depth > 0 && i === 0 && kind !== top ? { list: kind === 'ol' ? ('numbered-list' as const) : ('bulleted-list' as const) } : {};
    out.push({ type: 'list-item', ...(depth > 0 ? { depth } : {}), ...list, children: inlinesOf(it.spans) });
    for (const sub of it.lists) itemNodes(sub.items, Math.min(depth + 1, MAX_LIST_LEVELS - 1), top, sub.kind, out);
  });
}

/** The model as the editor's nodes; an empty model is one empty paragraph. */
export function modelNodes(blocks: readonly Block[]): RichBlock[] {
  const out = blocks.map((b): RichBlock => {
    if (b.kind === 'p') return { type: 'paragraph', ...(b.align ? { align: b.align } : {}), children: inlinesOf(b.spans) };
    if (b.kind === 'h') return { type: 'heading', ...(b.align ? { align: b.align } : {}), children: inlinesOf(b.spans) };
    if (b.kind === 'hr') return { type: 'rule', children: [{ text: '' }] };
    if (b.kind === 'quote') return { type: 'quote', children: modelNodes(b.children) };
    if (b.kind === 'img') return { type: 'image', cid: b.cid, alt: b.alt, size: b.size, children: [{ text: '' }] };
    const children: ListItemElement[] = [];
    itemNodes(b.items, 0, b.kind, b.kind, children);
    return { type: b.kind === 'ul' ? 'bulleted-list' : 'numbered-list', children };
  });
  return out.length > 0 ? out : [{ type: 'paragraph', children: [{ text: '' }] }];
}

/** A line of the editor as spans, white space as the HTML will show it (a typed line break stays one). */
function spansOf(children: readonly RichInline[]): Span[] {
  const raw: Span[] = [];
  const add = (t: RichText, href: string) => {
    const marks = { bold: t.bold === true, italic: t.italic === true, underline: t.underline === true, strike: t.strike === true, href, color: t.color ?? '', bg: t.bg ?? '', size: t.size ?? ('' as TextSize) };
    t.text.split('\n').forEach((piece, i) => {
      if (i > 0) raw.push({ text: '\n', ...marks });
      if (piece !== '') raw.push({ text: piece.replace(/[ \t\r\f]+/g, ' '), ...marks });
    });
  };
  for (const c of children) {
    if ('type' in c) for (const t of c.children) add(t, c.url);
    else add(c, '');
  }
  // The HTML of a line that ends in a break draws an empty last line, which reading it back keeps.
  if (raw.map((s) => s.text).join('').endsWith('\n')) raw.push({ text: '\n', ...PLAIN });
  return trimSpans(raw);
}

/** A flat run of the editor's list items as nested items: an item goes under the one before it when it is deeper, and never more than one level deeper than that one. */
function nestedItems(lis: readonly ListItemElement[], kind: 'ul' | 'ol'): Item[] {
  const root: Item[] = [];
  const levels: Item[][] = [root];
  for (const li of lis) {
    const depth = Math.max(0, Math.min(li.depth ?? 0, root.length === 0 ? 0 : levels.length, MAX_LIST_LEVELS - 1));
    const item: Item = { spans: spansOf(li.children), lists: [] };
    if (depth >= levels.length) {
      const parent = levels[depth - 1]?.at(-1);
      const list: ListBlock = { kind: li.list ? (li.list === 'numbered-list' ? 'ol' : 'ul') : kind, items: [] };
      parent?.lists.push(list);
      levels[depth] = list.items;
    }
    levels.length = depth + 1;
    levels[depth]?.push(item);
  }
  return root;
}

/** The editor's nodes as the model. */
export function nodesModel(nodes: readonly RichBlock[]): Block[] {
  return nodes.flatMap((n): Block[] => {
    if (n.type === 'paragraph') return [{ kind: 'p', spans: spansOf(n.children), align: n.align ?? '' }];
    if (n.type === 'heading') return [{ kind: 'h', spans: spansOf(n.children), align: n.align ?? '' }];
    if (n.type === 'rule') return [{ kind: 'hr' }];
    if (n.type === 'image') return [{ kind: 'img', cid: n.cid, alt: n.alt, size: n.size }];
    if (n.type === 'quote') {
      const children = nodesModel(n.children);
      return children.length > 0 ? [{ kind: 'quote', children }] : [];
    }
    const kind = n.type === 'numbered-list' ? 'ol' : 'ul';
    const items = nestedItems(n.children, kind);
    return items.length > 0 ? [{ kind, items }] : [];
  });
}

/** What the editor hands the store: the plain text and the canonical HTML of its nodes. */
export function bodyOf(nodes: readonly RichBlock[]): { text: string; html: string } {
  const model = nodesModel(nodes);
  return { text: modelText(model), html: modelHtml(model) };
}

/** A saved body as the editor's nodes: its HTML, else its text. */
export function nodesOfBody(body: { text: string; html: string }): RichBlock[] {
  return modelNodes(body.html.trim() !== '' ? htmlToModel(body.html) : textToModel(body.text));
}

/** Pasted HTML as nodes, reduced to the compose set. */
export const nodesOfHtml = (html: string): RichBlock[] => modelNodes(htmlToModel(html));

/** Pasted plain text as nodes. */
export const nodesOfText = (text: string): RichBlock[] => modelNodes(textToModel(text));
