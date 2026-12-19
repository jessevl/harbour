/**
 * @file buildingScenes.ts
 * @description The onboarding band: the harbour builds as the steps go. The house stands from the first step; the mailbox arrives with Email (its flag up while the question is open, a letter in the slot for "Something else"), the calendar with Calendar (its header coral while asked), the card drawer with Contacts, the key with Sign in, and with Done the house's windows are lit and the lamp is on. One coral detail per step.
 * Redrawn for Frameer's clay kit from Harbour's original drawings.
 * Used by: scenes.ts.
 */
import type { Clay } from '@frameer/clay/clay';
import { clayHue } from './hues';
import { bollard, calBlock, drawer, house, key, lamp, mailbox, slab, tree, water } from './objects';

/** The band's picture at a step: 1 to 6, and 7 for Email's "Something else". */
function building(K: Clay, step: number): void {
  const n = step === 7 ? 2 : step;
  water(K, 3, 2.2, 5.6, 0.2);
  slab(K, 0, 0, 6, 4.2, 0.4);
  tree(K, 0.6, 0.6, 0.85);
  house(K, 1.8, 0.4, { w: 2.6, d: 2, h: 1.7, rh: 1, lit: n >= 6 ? 2 : 0, hue: 'brown' });
  if (n >= 3) calBlock(K, 4.9, 0.6, { head: n === 3 ? K.pal.coral : clayHue(K.pal, 'blue', 0.55) });
  if (n >= 4) drawer(K, 0.2, 2.4);
  if (n >= 2) mailbox(K, 3, 3.1, { flag: n === 2 ? 'up' : 'down', letter: step === 7 });
  if (n >= 5) key(K, 4.4, 3);
  lamp(K, 5.6, 3.9, n >= 6);
  bollard(K, 2.2, 4.1);
}

export const BUILDING_SCENES = {
  build1: (K: Clay) => building(K, 1),
  build2: (K: Clay) => building(K, 2),
  build3: (K: Clay) => building(K, 3),
  build4: (K: Clay) => building(K, 4),
  build5: (K: Clay) => building(K, 5),
  build6: (K: Clay) => building(K, 6),
  build2b: (K: Clay) => building(K, 7),
} as const;
