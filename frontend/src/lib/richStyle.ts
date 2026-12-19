/**
 * @file richStyle.ts
 * @description The styles the compose set keeps and how they are read on the client: a text colour and a highlight (a hex colour; rgb() and a few names are read as one), small or large text besides the normal size, and the alignment of a paragraph or the heading (centre, right), from `style` (color, background-color, background, font-size, text-align), `font` (color, size), `align` and `center`. A colour a mail client draws by itself anyway (near black or near white text, a near white highlight) is not kept, so a quoted original does not carry its default colours into the reply. The Go twin is backend/internal/sanitize/compose_style.go; both pass shared/compose-vectors.json.
 * Used by: richRead.ts.
 */
import type { Align, TextSize } from './richText';

const HEX = /^#([0-9a-f]{3}|[0-9a-f]{6})$/i;
const RGB = /^rgba?\(\s*(\d{1,3})\s*[, ]\s*(\d{1,3})\s*[, ]\s*(\d{1,3})\s*(?:[,/]\s*([\d.]+%?)\s*)?\)$/i;
const LENGTH = /^(\d+(?:\.\d+)?)\s*(px|pt|em|rem|%)?$/i;

const NAMED: Record<string, string> = { red: '#ff0000', blue: '#0000ff', green: '#008000', orange: '#ffa500', purple: '#800080', yellow: '#ffff00', gray: '#808080', grey: '#808080', pink: '#ffc0cb', teal: '#008080' };

const hex2 = (n: number): string => n.toString(16).padStart(2, '0');

/** A colour as "#rrggbb" in lower case, or '' when it is not one the set reads, is transparent, or is one a mail draws by itself (near black or near white text; near white as a highlight). */
export function composeColor(raw: string, highlight: boolean): string {
  const v = raw.trim().replace(/!important$/i, '').trim().toLowerCase();
  let r: number;
  let g: number;
  let b: number;
  const rgb = RGB.exec(v);
  if (HEX.test(v)) {
    let h = v.slice(1);
    if (h.length === 3) h = [...h].map((c) => c + c).join('');
    const n = Number.parseInt(h, 16);
    r = n >> 16;
    g = (n >> 8) & 0xff;
    b = n & 0xff;
  } else if (rgb) {
    r = Number(rgb[1]);
    g = Number(rgb[2]);
    b = Number(rgb[3]);
    if (r > 255 || g > 255 || b > 255) return '';
    if (rgb[4] !== undefined) {
      const a = Number.parseFloat(rgb[4].replace(/%$/, ''));
      if (Number.isNaN(a) || a === 0) return '';
    }
  } else if (NAMED[v]) {
    return composeColor(NAMED[v], highlight);
  } else return '';
  const hi = Math.max(r, g, b);
  const lo = Math.min(r, g, b);
  if (hi - lo <= 12) {
    if (highlight && hi >= 0xf0) return '';
    if (!highlight && (hi <= 0x45 || hi >= 0xe8)) return '';
  }
  return `#${hex2(r)}${hex2(g)}${hex2(b)}`;
}

/** A font-size read as small or large ('' is the normal size); null when it says nothing. */
export function composeSize(raw: string): TextSize | null {
  const v = raw.trim().replace(/!important$/i, '').trim().toLowerCase();
  if (['xx-small', 'x-small', 'small', 'smaller'].includes(v)) return 'small';
  if (['medium', 'initial', 'inherit', 'unset'].includes(v)) return '';
  if (['large', 'x-large', 'xx-large', 'xxx-large', 'larger'].includes(v)) return 'large';
  const m = LENGTH.exec(v);
  if (!m) return null;
  let n = Number(m[1]);
  if (m[2] === 'pt') n = (n * 4) / 3;
  else if (m[2] === 'em' || m[2] === 'rem') n *= 16;
  else if (m[2] === '%') n = (n * 16) / 100;
  if (n <= 12.5) return 'small';
  if (n >= 17.5) return 'large';
  return '';
}

/** A style attribute's declarations by lower-case property. */
export function styleDecls(style: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const d of style.split(';')) {
    const at = d.indexOf(':');
    if (at < 0) continue;
    out.set(d.slice(0, at).trim().toLowerCase(), d.slice(at + 1).trim());
  }
  return out;
}

/** The marks an element's own style (and a font tag's attributes) put on the text inside it, on top of `marks`. */
export function styledMarks<M extends { color: string; bg: string; size: TextSize }>(el: Element, tag: string, marks: M): M {
  const out = { ...marks };
  const style = el.getAttribute('style');
  if (style) {
    const d = styleDecls(style);
    const color = d.get('color');
    if (color !== undefined) out.color = composeColor(color, false);
    for (const k of ['background', 'background-color']) {
      const v = d.get(k);
      if (v !== undefined) out.bg = composeColor(v, true);
    }
    const size = d.get('font-size');
    if (size !== undefined) {
      const s = composeSize(size);
      if (s !== null) out.size = s;
    }
  }
  if (tag === 'font') {
    const color = el.getAttribute('color');
    if (color) out.color = composeColor(color, false);
    const size = (el.getAttribute('size') ?? '').trim();
    if (size !== '') {
      const k = Number.parseInt(size.replace(/^\+/, ''), 10);
      if (!Number.isNaN(k)) {
        const plus = size.startsWith('+');
        if (k <= 2 && !plus) out.size = 'small';
        else if (k >= 5 || (plus && k >= 2)) out.size = 'large';
        else out.size = '';
      }
    }
  }
  return out;
}

/** The alignment an element asks for ('' for the start of the line); null when it says nothing. */
export function alignOf(el: Element, tag: string): Align | null {
  let v = '';
  const style = el.getAttribute('style');
  if (style) v = (styleDecls(style).get('text-align') ?? '').toLowerCase();
  if (v === '') v = (el.getAttribute('align') ?? '').trim().toLowerCase();
  if (v === '' && tag === 'center') v = 'center';
  if (['center', '-webkit-center', '-moz-center'].includes(v)) return 'center';
  if (['right', 'end', '-webkit-right'].includes(v)) return 'right';
  if (['left', 'start', 'justify'].includes(v)) return '';
  return null;
}
