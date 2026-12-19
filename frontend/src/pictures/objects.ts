/**
 * @file objects.ts
 * @description Harbour's clay objects on Frameer's clay kit, each drawn back to front at a ground position (x, y): the quay slab and the water, the house, the mailbox, the bollard, the calendar block, the key, the server, a tree, a lamp and a crate. Grey with the palette's tints; the only coral is the one detail the scene passes in (a flag, a header, a lit window, a rope, a key tab).
 * Redrawn for Frameer's clay kit from Harbour's original drawings.
 * Used by: scenes.ts, the sync buoy.
 */
import { material, type Clay } from '@frameer/clay/clay';
import { mix } from '@frameer/icons/palette';
import { clayHue, type Hue } from './hues';

/** A face on the front-left plane (y constant). */
export function fl(K: Clay, y: number, x0: number, x1: number, z0: number, z1: number, fill: string): void {
  K.poly([[x0, y, z0], [x1, y, z0], [x1, y, z1], [x0, y, z1]], fill);
}

/** A face on the front-right plane (x constant). */
export function fr(K: Clay, x: number, y0: number, y1: number, z0: number, z1: number, fill: string): void {
  K.poly([[x, y0, z0], [x, y1, z0], [x, y1, z1], [x, y0, z1]], fill);
}

/** The ground a scene stands on: a slab with its shadow. */
export function slab(K: Clay, x: number, y: number, w: number, d: number, h = 0.4, color?: string): void {
  K.shadow(x + w / 2, y + d / 2, -h, Math.max(w, d) * 0.62, 0.14);
  K.box(x, y, -h, w, d, h, color ?? K.pal.g[2]);
}

/** A pool of water level with the slab's foot, with two faint rings. */
export function water(K: Clay, x: number, y: number, r: number, t = 0.16): void {
  const { g } = K.pal;
  K.disc(x, y, -0.42, r, clayHue(K.pal, 'blue', t));
  K.ring(x, y, -0.42, r * 0.82, mix(g[1], clayHue(K.pal, 'blue', 0.4), 0.3), 1, 0.9);
  K.ring(x, y, -0.42, r * 0.64, mix(g[1], clayHue(K.pal, 'blue', 0.4), 0.3), 1, 0.7);
}

export interface HouseOptions {
  w?: number;
  d?: number;
  h?: number;
  rh?: number;
  /** How many windows are lit (the first n), in the palette's warm coral light. */
  lit?: number;
  windows?: number;
  hue?: Hue;
  chimney?: boolean;
  z?: number;
}

/** A house: walls, a gable roof with a ridge, windows, a door and a chimney. A lit window is the scene's coral. */
export function house(K: Clay, x: number, y: number, o: HouseOptions = {}): void {
  const { g, coralLight } = K.pal;
  const w = o.w ?? 2.6;
  const d = o.d ?? 2.2;
  const h = o.h ?? 1.7;
  const rh = o.rh ?? 1.1;
  const z = o.z ?? 0;
  const ov = 0.14;
  const wall = g[1];
  const roof = o.hue ? clayHue(K.pal, o.hue, 0.5) : g[5];
  K.shadow(x + w / 2, y + d / 2, z, Math.max(w, d) * 0.8, 0.18);
  K.box(x, y, z, w, d, h, wall);
  if (o.chimney !== false) K.box(x + w * 0.66, y + d * 0.18, z + h + rh * 0.35, 0.32, 0.32, rh * 0.75, g[4]);
  K.poly([[x + w, y - ov, z + h], [x + w, y + d + ov, z + h], [x + w, y + d / 2, z + h + rh]], material(wall, K.pal).r);
  const rm = material(roof, K.pal);
  K.poly([[x - ov, y + d + ov, z + h - 0.05], [x + w + ov, y + d + ov, z + h - 0.05], [x + w + ov, y + d / 2, z + h + rh], [x - ov, y + d / 2, z + h + rh]], mix(rm.t, rm.l, 0.35));
  K.line([x - ov, y + d / 2, z + h + rh], [x + w + ov, y + d / 2, z + h + rh], rm.e, 1);
  const n = o.windows ?? 2;
  const ww = 0.42;
  const wh = 0.5;
  const gap = (w - n * ww) / (n + 1);
  for (let i = 0; i < n; i++) {
    const x0 = x + gap + i * (ww + gap);
    const lit = i < (o.lit ?? 0);
    fl(K, y + d + 0.01, x0 - 0.05, x0 + ww + 0.05, z + h * 0.42 - 0.05, z + h * 0.42 + wh + 0.05, mix(wall, '#FFFFFF', 0.5));
    fl(K, y + d + 0.02, x0, x0 + ww, z + h * 0.42, z + h * 0.42 + wh, lit ? coralLight : mix(g[5], g[6], 0.3));
    if (lit) K.glow(x0 + ww / 2, y + d + 0.3, z + h * 0.6, 0.9 * K.s, K.pal.warm, 0.22);
  }
  fr(K, x + w + 0.01, y + d * 0.35, y + d * 0.35 + 0.5, z, z + 0.95, clayHue(K.pal, 'brown', 0.55));
  fr(K, x + w + 0.02, y + d * 0.35 + 0.38, y + d * 0.35 + 0.44, z + 0.45, z + 0.5, g[7]);
}

/** A mailbox on a post. `flag` 'up' raises the flag (coral by default), 'down' lowers it in grey; `letter` slips one in the slot. */
export function mailbox(K: Clay, x: number, y: number, o: { flag?: 'up' | 'down'; flagColor?: string; letter?: boolean } = {}): void {
  const { g, coral } = K.pal;
  K.shadow(x + 0.3, y + 0.45, 0, 0.6, 0.18);
  K.box(x + 0.2, y + 0.35, 0, 0.14, 0.14, 0.95, g[6]);
  K.box(x, y, 0.95, 0.55, 0.9, 0.5, g[1]);
  K.box(x - 0.04, y - 0.04, 1.45, 0.63, 0.98, 0.09, mix(g[1], g[5], 0.35));
  fl(K, y + 0.91, x + 0.12, x + 0.43, 1.0, 1.3, mix(g[6], g[1], 0.2));
  fl(K, y + 0.92, x + 0.16, x + 0.39, 1.18, 1.22, g[2]);
  const fc = o.flagColor ?? coral;
  if (o.flag === 'up') {
    K.box(x + 0.6, y + 0.2, 1.05, 0.05, 0.06, 0.62, g[6]);
    K.box(x + 0.6, y + 0.26, 1.42, 0.05, 0.32, 0.22, fc);
  } else {
    K.box(x + 0.6, y + 0.2, 1.1, 0.05, 0.62, 0.06, g[6]);
    K.box(x + 0.6, y + 0.62, 1.16, 0.05, 0.2, 0.06, o.flagColor ?? g[5]);
  }
  if (o.letter) K.box(x + 0.15, y + 0.65, 1.3, 0.25, 0.04, 0.32, g[0], { flat: true });
}

/** A mooring bollard; the rope round it is grey unless the scene gives it its coral. */
export function bollard(K: Clay, x: number, y: number, o: { rope?: string } = {}): void {
  const { g } = K.pal;
  const rope = o.rope ?? clayHue(K.pal, 'brown', 0.6);
  K.shadow(x, y, 0, 0.7, 0.2);
  K.cyl(x, y, 0, 0.32, 0.62, g[6]);
  K.ring(x, y, 0.32, 0.36, rope, 0.12 * K.s);
  K.ring(x, y, 0.42, 0.36, rope, 0.12 * K.s);
  K.cyl(x, y, 0.62, 0.46, 0.16, g[6]);
}

/** A block calendar: a page with its header band (coral when it is the current thing), a grid of days and two rings. */
export function calBlock(K: Clay, x: number, y: number, o: { head?: string } = {}): void {
  const { g } = K.pal;
  const w = 1.3;
  const d = 0.8;
  const h = 1.45;
  const head = o.head ?? clayHue(K.pal, 'blue', 0.55);
  K.shadow(x + w / 2, y + d / 2, 0, 1.1, 0.18);
  K.box(x, y, 0, w, d, h, g[1]);
  fl(K, y + d + 0.01, x, x + w, h - 0.36, h, head);
  fr(K, x + w + 0.01, y, y + d, h - 0.36, h, mix(head, '#000000', 0.12));
  for (let r = 0; r < 3; r++) for (let c = 0; c < 4; c++) fl(K, y + d + 0.02, x + 0.14 + c * 0.28, x + 0.3 + c * 0.28, 0.2 + r * 0.3, 0.34 + r * 0.3, r === 1 && c === 2 ? g[6] : g[3]);
  K.cyl(x + 0.35, y + 0.4, h, 0.06, 0.18, g[6]);
  K.cyl(x + 0.95, y + 0.4, h, 0.06, 0.18, g[6]);
}

export function tree(K: Clay, x: number, y: number, s = 1): void {
  K.shadow(x, y, 0, 0.75 * s, 0.18);
  K.cyl(x, y, 0, 0.1 * s, 0.7 * s, K.pal.g[5]);
  K.sphere(x, y, 1.15 * s, 0.62 * s, clayHue(K.pal, 'green', 0.42));
}

export function lamp(K: Clay, x: number, y: number, lit = false): void {
  const { g, coralLight } = K.pal;
  K.shadow(x, y, 0, 0.4, 0.18);
  K.cyl(x, y, 0, 0.16, 0.12, g[6]);
  K.cyl(x, y, 0.12, 0.05, 2.1, g[6]);
  if (lit) K.glow(x, y, 2.3, 1.4 * K.s, K.pal.warm, 0.4);
  K.cyl(x, y, 2.18, 0.2, 0.06, g[6]);
  K.sphere(x, y, 2.38, 0.2, lit ? coralLight : g[1]);
}

export function crate(K: Clay, x: number, y: number, z = 0, s = 0.7): void {
  const c = K.pal.g[3];
  K.shadow(x + s / 2, y + s / 2, z, s * 0.9, 0.16);
  K.box(x, y, z, s, s, s * 0.8, c);
  K.line([x + 0.05, y + s, z + s * 0.4], [x + s - 0.05, y + s, z + s * 0.4], mix(c, '#000000', 0.12), 1);
}

/** A key on a ring with a tab; the tab is the scene's coral. */
export function key(K: Clay, x: number, y: number): void {
  const { g, coral } = K.pal;
  K.shadow(x + 1, y + 0.4, 0, 1.4, 0.18);
  K.cyl(x, y + 0.4, 0, 0.55, 0.14, g[5]);
  K.disc(x, y + 0.4, 0.14, 0.24, g[2]);
  K.box(x + 0.45, y + 0.3, 0, 1.6, 0.2, 0.14, g[5]);
  K.box(x + 1.55, y + 0.5, 0, 0.16, 0.25, 0.14, g[5]);
  K.box(x + 1.85, y + 0.5, 0, 0.16, 0.18, 0.14, g[5]);
  K.box(x - 0.6, y + 0.85, 0, 0.5, 0.35, 0.1, coral);
}

/** A small home server: two stacked units with indicator lights and a vent. */
export function server(K: Clay, x: number, y: number): void {
  const { g } = K.pal;
  K.shadow(x + 0.8, y + 0.6, 0, 1.4, 0.2);
  K.box(x, y, 0, 1.6, 1.1, 0.5, g[3]);
  K.box(x, y, 0.55, 1.6, 1.1, 0.5, g[2]);
  for (const z0 of [0, 0.55]) {
    fl(K, y + 1.11, x + 0.2, x + 0.34, z0 + 0.18, z0 + 0.32, g[6]);
    fl(K, y + 1.11, x + 0.55, x + 1.4, z0 + 0.2, z0 + 0.24, g[5]);
    fl(K, y + 1.11, x + 0.55, x + 1.2, z0 + 0.3, z0 + 0.34, g[4]);
  }
}

/** A card drawer: a wooden cabinet with its front open on a row of cards, one with a coral tab (the address book). */
export function drawer(K: Clay, x: number, y: number): void {
  const { g, coral } = K.pal;
  const wood = mix(g[3], clayHue(K.pal, 'brown', 0.6), 0.28);
  K.shadow(x + 0.8, y + 0.9, 0, 1.4, 0.18);
  K.box(x, y, 0, 1.6, 1.2, 0.9, wood);
  K.box(x + 0.12, y + 1.2, 0.1, 1.36, 0.75, 0.62, mix(wood, '#FFFFFF', 0.12));
  const cards: Array<[number, number, string]> = [[0.25, 0.42, g[0]], [0.45, 0.5, g[1]], [0.68, 0.38, g[0]], [0.9, 0.56, g[0]], [1.12, 0.44, g[1]]];
  cards.forEach(([, height, color], i) => {
    K.box(x + 0.2, y + 1.25 + i * 0.12, 0.5, 1.2, 0.05, height, color);
    if (i === 3) K.box(x + 0.95, y + 1.25 + i * 0.12, 0.5 + height, 0.3, 0.05, 0.14, coral);
  });
  fl(K, y + 1.96, x + 0.62, x + 0.98, 0.36, 0.46, g[6]);
}
