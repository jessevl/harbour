/**
 * @file chipHighlight.ts
 * @description The highlights of the typed line: the parser's spans as pieces of the text, each with the hue it wears (people in their own, a repeat, date or time in orange, the place in teal, the calendar in gray). Adjacent repeat, date and time spans, with only blanks between, are one piece "every wed 16:45 to 18:15".
 * Used by: the chip entry.
 */
import type { Hue, Person } from '@/api/types';
import type { Span } from '@/lib/when/types';

export interface Piece {
  start: number;
  end: number;
  hue: Hue;
}

const WHEN_KINDS = new Set(['repeat', 'date', 'time']);

/** Spans as highlights: adjacent repeat, date and time spans (only blanks between) are one highlight "every wed 16:45 to 18:15". */
export function highlightPieces(text: string, spans: readonly Span[], people: readonly Person[]): Piece[] {
  const pieces: Array<Piece & { when: boolean }> = [];
  for (const span of [...spans].sort((a, b) => a.start - b.start)) {
    const when = WHEN_KINDS.has(span.kind);
    const last = pieces[pieces.length - 1];
    if (when && last?.when && text.slice(last.end, span.start).trim() === '') {
      last.end = span.end;
      continue;
    }
    const hue: Hue = span.kind === 'for' ? (people.find((p) => p.name.toLowerCase() === span.text.toLowerCase())?.hue ?? 'gray') : span.kind === 'place' ? 'teal' : span.kind === 'guest' ? 'blue' : span.kind === 'calendar' ? 'gray' : 'orange';
    pieces.push({ start: span.start, end: span.end, hue, when });
  }
  return pieces;
}

