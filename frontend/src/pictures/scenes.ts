/**
 * @file scenes.ts
 * @description The section pictures as scenes on the clay kit, each one object (or a small group) with one coral detail: Mail is a mailbox with its flag up and a letter in the slot, Calendar a block calendar with a coral header, Contacts two little houses with a window lit, Family a cottage with a lit window and a tree, Today the same cottage in teal with its windows dark, Meals a few crates on a lawn, Settings a key and a small server, Care a street of home, school, daycare and the grandparents' cottage with one window lit, Oma and Opa that cottage and a tree, Sign-in the harbour with its quay, house, lamp and bollards, the rope round one bollard in coral, and the onboarding band (build1 to build6 and build2b, in buildingScenes.ts). The scene list is separate from the canvas so the types and tests need no canvas.
 * Redrawn for Frameer's clay kit from Harbour's original drawings.
 * Used by: Pictures.
 */
import type { Clay } from '@frameer/clay/clay';
import { mix } from '@frameer/icons/palette';
import { BUILDING_SCENES } from './buildingScenes';
import { clayHue } from './hues';
import { bollard, calBlock, crate, house, key, lamp, mailbox, server, slab, tree, water } from './objects';

export type BuildingScene = keyof typeof BUILDING_SCENES;

export type PictureSection = 'mail' | 'calendar' | 'contacts' | 'family' | 'today' | 'meals' | 'settings' | 'signin' | 'care' | 'oma' | BuildingScene;

export const PICTURE_SECTIONS: readonly PictureSection[] = ['mail', 'calendar', 'contacts', 'family', 'today', 'meals', 'settings', 'signin', 'care', 'oma', ...(Object.keys(BUILDING_SCENES) as BuildingScene[])];

/** A lawn under a small scene: a thin slab tinted toward green. */
function lawn(K: Clay, x: number, y: number, w: number, d: number): void {
  K.shadow(x + w / 2, y + d / 2, -0.2, Math.max(w, d) * 0.62, 0.12);
  K.box(x, y, -0.2, w, d, 0.2, mix(K.pal.g[2], clayHue(K.pal, 'green', 0.4), 0.3));
}

export const SCENES: Readonly<Record<PictureSection, (K: Clay) => void>> = {
  ...BUILDING_SCENES,
  mail(K) {
    mailbox(K, 0, 0, { flag: 'up', letter: true });
    crate(K, -0.9, 0.9, 0, 0.55);
  },
  calendar(K) {
    calBlock(K, 0, 0, { head: K.pal.coral });
    crate(K, 1.7, 0.4, 0, 0.5);
  },
  contacts(K) {
    lawn(K, -0.6, -0.5, 7.4, 3.4);
    house(K, 0, 0, { w: 2.4, d: 2, h: 1.6, rh: 1, hue: 'teal', lit: 1 });
    house(K, 3.4, 0.5, { w: 2.2, d: 1.8, h: 1.3, rh: 0.9, hue: 'blue', chimney: false });
    tree(K, 6.2, 0.4, 0.7);
  },
  family(K) {
    lawn(K, -0.6, -0.5, 4.2, 3.4);
    house(K, 0, 0, { w: 2.6, d: 2.2, h: 1.6, rh: 1.1, hue: 'green', lit: 1 });
    tree(K, 3.2, 0.3, 0.7);
  },
  today(K) {
    // the seed's cottage: teal roof, every window dark until the evening, a tree beside it.
    lawn(K, -0.6, -0.5, 4.2, 3.4);
    house(K, 0, 0, { w: 2.6, d: 2.2, h: 1.6, rh: 1.1, hue: 'teal', lit: 0 });
    tree(K, 3.2, 0.3, 0.7);
  },
  meals(K) {
    // The pot of the meals page: Frameer's kit has no pot, so crates and a small tree on a lawn stand in for it.
    lawn(K, -0.6, -0.5, 3.4, 2.6);
    crate(K, 0.2, 0.3, 0, 1.1);
    crate(K, 1.7, 0.9, 0, 0.6);
    tree(K, 2.6, 0.1, 0.5);
  },
  settings(K) {
    K.shadow(1, 0.6, 0, 1.8, 0.1);
    K.box(-1.1, -0.4, -0.12, 4, 2.6, 0.12, K.pal.g[2]);
    key(K, 0, 0);
    server(K, 1.2, 1.1);
  },
  care(K) {
    // the seed's street: home, the school with its tower, the daycare and the cottage with its window lit, on plots along one line that runs across the picture (equal x + y), back to front; the lit window is the one coral detail.
    const plot = (i: number, hue: 'teal' | 'yellow' | 'green' | 'brown'): [number, number] => {
      const x = i * 4.6;
      const y = -i * 4.6;
      K.shadow(x + 1.7, y + 1.7, -0.2, 2.8, 0.12);
      K.box(x - 0.2, y - 0.2, -0.2, 3.8, 3.8, 0.2, mix(K.pal.g[2], clayHue(K.pal, hue, 0.4), 0.3));
      return [x, y];
    };
    let [x, y] = plot(0, 'teal');
    house(K, x + 0.4, y + 0.5, { w: 2.4, d: 2, h: 1.6, rh: 1, hue: 'teal', lit: 0 });
    [x, y] = plot(1, 'yellow');
    house(K, x - 0.1, y + 0.6, { w: 3, d: 2, h: 1.5, rh: 0.9, hue: 'yellow', lit: 0, windows: 3, chimney: false });
    [x, y] = plot(2, 'green');
    house(K, x + 0.2, y + 0.2, { w: 2.2, d: 1.8, h: 1.3, rh: 0.9, hue: 'green', lit: 0, chimney: false });
    [x, y] = plot(3, 'brown');
    house(K, x + 0.4, y + 0.4, { w: 2.1, d: 1.8, h: 1.3, rh: 0.95, hue: 'brown', lit: 1 });
    tree(K, x + 3.0, y + 0.4, 0.75);
  },
  oma(K) {
    lawn(K, -0.6, -0.5, 4.4, 3.4);
    house(K, 0, 0, { w: 2.2, d: 1.9, h: 1.4, rh: 1, hue: 'brown', lit: 1 });
    tree(K, 2.9, 0.3, 0.7);
  },
  signin(K) {
    const { coral } = K.pal;
    water(K, 4.2, 3.2, 7.4, 0.2);
    slab(K, 0, 0, 8.2, 5.6, 0.45);
    tree(K, 0.8, 0.8, 1);
    house(K, 2.6, 0.5, { w: 3, d: 2.4, h: 1.9, rh: 1.2, hue: 'teal' });
    tree(K, 7.2, 0.9, 0.85);
    calBlock(K, 0.5, 2.6, { head: clayHue(K.pal, 'blue', 0.55) });
    mailbox(K, 3.6, 4.1, { flag: 'down' });
    lamp(K, 2.2, 4.9);
    bollard(K, 5.6, 5.1, { rope: coral });
    bollard(K, 7.6, 5.1);
  },
};
