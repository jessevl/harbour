/**
 * @file recipientRank.ts
 * @description The order of the suggestions under a recipient field: the best match for the typed text first, and a person before a home when they match equally, so Enter on "koos" picks Koos and not "The Bakker home" (which would mail or invite the whole household). A home goes first only when the text matches its name better than any person's.
 * Used by: ui/RecipientField (the compose To, Cc and Bcc rows and the event panel's guests).
 */
import type { RecipientHit } from '@/api/composeTypes';

/** How well `text` matches a name: 5 the whole name, 4 the start of it, 3 the start of a word in it, 2 inside it, 0 not at all. */
function nameScore(name: string, text: string): number {
  const n = name.toLowerCase();
  if (n === text) return 5;
  if (n.startsWith(text)) return 4;
  if (n.split(/[\s.\-_@]+/).some((w) => w.startsWith(text))) return 3;
  return n.includes(text) ? 2 : 0;
}

/** The suggestions best match first; equal matches keep the server's order, a person before a home. */
export function rankHits(hits: readonly RecipientHit[], typed: string): RecipientHit[] {
  const text = typed.trim().toLowerCase();
  const score = (hit: RecipientHit): number => Math.max(nameScore(hit.name, text), hit.kind === 'person' ? nameScore(hit.address, text) - 1 : 0) * 2 + (hit.kind === 'person' ? 1 : 0);
  return hits
    .map((hit, index) => ({ hit, index, s: score(hit) }))
    .sort((a, b) => b.s - a.s || a.index - b.index)
    .map((x) => x.hit);
}
