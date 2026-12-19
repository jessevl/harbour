/**
 * @file segments.ts
 * @description Cuts pasted text at the spans the server recognised, for the paste box to tint.
 * Used by: the paste box and its tests.
 */
import type { ParseSpan, SpanField } from '@/api/contactsTypes';

/** Splits the text at the spans (which never overlap once sorted; an overlapping one is dropped). */
export function segments(text: string, spans: readonly ParseSpan[]): Array<{ text: string; field?: SpanField }> {
  const out: Array<{ text: string; field?: SpanField }> = [];
  let at = 0;
  for (const span of [...spans].sort((a, b) => a.start - b.start)) {
    if (span.start < at || span.end > text.length || span.end <= span.start) continue;
    if (span.start > at) out.push({ text: text.slice(at, span.start) });
    out.push({ text: text.slice(span.start, span.end), field: span.field });
    at = span.end;
  }
  if (at < text.length) out.push({ text: text.slice(at) });
  return out;
}
