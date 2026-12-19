/**
 * @file cardHue.ts
 * @description The hue and initial of a card's avatar: a household person's own hue, or one of the ten from the card id (never coral).
 * Used by: the contacts avatars.
 */
import type { Card } from '@/api/davTypes';
import { HUES, type Hue, type Person } from '@/api/types';

/** The hue a card's avatar has: the household person's own, or one of the ten from the id. */
export function hueOfCard(card: Card, people: readonly Person[]): Hue {
  const person = card.user ? people.find((p) => p.id === card.user) : undefined;
  if (person) return person.hue;
  let sum = 0;
  for (const ch of card.id) sum = (sum * 31 + ch.charCodeAt(0)) % 997;
  const pool = HUES.filter((h) => h !== 'gray');
  return pool[sum % pool.length] ?? 'gray';
}

export function initialOf(card: Card): string {
  const words = card.name.full.replace(/^(the|de|het)\s+/i, '').trim();
  return (words.charAt(0) || '?').toUpperCase();
}
