/**
 * @file guests.ts
 * @description Guests in a typed line, found before the other matchers run: an e-mail address ("with anna@example.test", "met anna@example.test en bob@example.test") and "with <name>" / "met <name>" where the name is one of the household's contacts (full name, or a first name that only one contact has; the household's own people are left to the people matcher). The words, with their connector, are blanked to spaces in the line the matchers see, so offsets stay the same and neither the title nor the place takes them. Mirrors backend/internal/extract/when/guests.go; both run shared/when-vectors.json.
 * Used by: index.ts.
 */
import { tokenize } from './tokenize';
import type { Span, WhenContext, WhenGuest } from './types';

const EMAIL = /(\b(?:with|met|and|en)\s+)?([A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)+)/gi;

const blank = (text: string, start: number, end: number) => text.slice(0, start) + ' '.repeat(end - start) + text.slice(end);

export interface Found {
  /** The line with the guests' words blanked. */
  masked: string;
  guests: WhenGuest[];
  spans: Span[];
}

export function findGuests(text: string, ctx: WhenContext): Found {
  let masked = text;
  const guests: WhenGuest[] = [];
  const spans: Span[] = [];
  const add = (guest: WhenGuest) => {
    if (!guests.some((g) => g.email.toLowerCase() === guest.email.toLowerCase())) guests.push(guest);
  };
  const re = new RegExp(EMAIL.source, 'gi');
  for (let m = re.exec(text); m; m = re.exec(text)) {
    const lead = m[1]?.length ?? 0;
    const start = m.index + lead;
    const end = m.index + m[0].length;
    add({ email: m[2] ?? '', name: '' });
    spans.push({ kind: 'guest', start, end, text: text.slice(start, end) });
    masked = blank(masked, m.index, end);
  }
  const contacts = (ctx.contacts ?? []).filter((c) => c.email !== '');
  if (contacts.length > 0) {
    const households = new Set(ctx.people.map((p) => tokenize(p.name)[0]?.norm ?? ''));
    const norms = contacts.map((c) => ({ contact: c, norms: tokenize(c.name).map((t) => t.norm) })).filter((e) => e.norms.length > 0 && !households.has(e.norms[0] ?? ''));
    const firsts = new Map<string, number>();
    for (const e of norms) firsts.set(e.norms[0] ?? '', (firsts.get(e.norms[0] ?? '') ?? 0) + 1);
    const tokens = tokenize(masked);
    for (let i = 0; i < tokens.length; i++) {
      const w = tokens[i]?.norm;
      if (w !== 'with' && w !== 'met') continue;
      let best: { len: number; email: string; name: string } | null = null;
      for (const e of norms) {
        const options = e.norms.length > 1 ? [e.norms] : [];
        if (firsts.get(e.norms[0] ?? '') === 1) options.push([e.norms[0] ?? '']);
        for (const option of options) {
          if (option.every((n, k) => tokens[i + 1 + k]?.norm === n) && (!best || option.length > best.len)) best = { len: option.length, email: e.contact.email, name: e.contact.name };
        }
      }
      if (!best) continue;
      const start = tokens[i + 1]?.start ?? 0;
      const end = tokens[i + best.len]?.end ?? start;
      add({ email: best.email, name: best.name });
      spans.push({ kind: 'guest', start, end, text: text.slice(start, end) });
      masked = blank(masked, tokens[i]?.start ?? 0, end);
    }
  }
  spans.sort((a, b) => a.start - b.start);
  return { masked, guests, spans };
}
