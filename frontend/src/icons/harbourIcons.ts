/**
 * @file harbourIcons.ts
 * @description Harbour's own line icons in the suite's line style, registered with Frameer's line kit: the rail sections (Mail as `letter`, Calendar, Contacts, Family), the set-up icons (Car, Meal, Tablet), the mail account icons (Feed, Work, Microsoft, Google, QR, Reply, Forward) and the kinds of care (School, Blocks, Pram, Bag, Armchair, Cottage, Swap, Sick, Handoff, Hours, Sun, Euro, Closed, Check-in). Drawn with the line kit, so they occlude, tint and answer back like Frameer's: the moving parts carry the classes motion.css moves (`lift`, `lt`, `day`, `door`, `r1` to `r3`).
 * Names Frameer already draws are used as they are, never drawn again: Frameer refuses them (`registerLineIcons` throws, `NewLineDefs` fails to compile), so its chrome and Harbour's screens draw the same thing. That covers people, phone and smartphone, key, lock, shield, server, cloud, globe, mail, bell, pin, places, copylink, quickview, more, home, settings, inbox, shared and the rest. A drawing with a Harbour meaning gets a name of its own (`letter`, the Mail section's mark, beside Frameer's plain `mail` envelope).
 * They are registered with `registerHarbourIcons()`, which the app calls once at start; it is safe to call again.
 * The menu verbs Frameer lacks (Snooze, Spam, Print, …) are drawn in ui/lineIcons.ts and registered here with the rest.
 * Used by: the app shell (registerHarbourIcons), the rail, the panes, the care screens.
 */
import { rr } from '@frameer/icons/glass';
import { registerLineIcons, type LineDef } from '@frameer/icons/line';
import { LINE_ICONS } from '@/ui/lineIcons';
import { circle, dot, HARBOUR_SECTIONS, RAYS, solid } from './sectionDrawings';

export const HARBOUR_SETUP = {
  car: {
    name: 'Car',
    draw: (h) => h.g('M4 15.5v-3.2l2-4.3A2 2 0 0 1 7.8 7h8.4a2 2 0 0 1 1.8 1.1l2 4.2v3.2a1.5 1.5 0 0 1-1.5 1.5H5.5A1.5 1.5 0 0 1 4 15.5Z') + h.i('M5 12h14', 1.4) + h.g(circle(7.8, 17, 1.9)) + h.g(circle(16.2, 17, 1.9)),
  },
  meal: {
    name: 'Meal',
    draw: (h) => h.g('M3.5 12h17a8.5 8.5 0 0 1-17 0Z') + `<g class="lift">${h.i('M9 8.5c-.8-1 .8-2 0-3M12 8.5c-.8-1 .8-2 0-3M15 8.5c-.8-1 .8-2 0-3', 1.5)}</g>`,
  },
  tablet: { name: 'Tablet', draw: (h) => h.g(rr(2.5, 4.5, 19, 15, 3)) + h.i('M7 15.5h4', 1.6) + dot(16.5, 9.5, 1.6, 'day') },
} satisfies Record<string, LineDef>;

export const HARBOUR_ACCOUNTS = {
  feed: {
    name: 'Feed',
    draw: (h) => h.g(rr(3, 3, 18, 18, 4.5)) + dot(8.2, 15.8, 1.6, 'n1') + h.i('M7.4 11.2a5.4 5.4 0 0 1 5.4 5.4', 1.7, 'n2') + h.i('M7.4 6.8a9.8 9.8 0 0 1 9.8 9.8', 1.7, 'n3'),
  },
  ms: { name: 'Microsoft account', draw: (h) => h.g(rr(3.5, 3.5, 7.6, 7.6, 1.6)) + h.g(rr(12.9, 3.5, 7.6, 7.6, 1.6)) + h.g(rr(3.5, 12.9, 7.6, 7.6, 1.6)) + h.g(rr(12.9, 12.9, 7.6, 7.6, 1.6)) },
  goog: { name: 'Google account', draw: (h) => h.g(circle(12, 12, 8.8)) + h.i('M12 12h6.4a6.4 6.4 0 1 1-1.9-4.6', 2) },
  work: { name: 'Work', draw: (h) => h.g(rr(3, 7, 18, 13, 3)) + h.i('M9 7V5.5A1.5 1.5 0 0 1 10.5 4h3A1.5 1.5 0 0 1 15 5.5V7M3 12.5h18', 1.6) },
  qr: {
    name: 'QR code',
    draw: (h) =>
      h.g(rr(3, 3, 7.5, 7.5, 1.6)) + h.g(rr(13.5, 3, 7.5, 7.5, 1.6)) + h.g(rr(3, 13.5, 7.5, 7.5, 1.6)) +
      `<rect x="14" y="14" width="2.6" height="2.6" rx=".6" fill="currentColor"/><rect x="18" y="18" width="2.6" height="2.6" rx=".6" fill="currentColor"/><rect x="18" y="14" width="2.6" height="2.6" rx=".6" fill="currentColor" opacity=".45"/><rect x="14" y="18" width="2.6" height="2.6" rx=".6" fill="currentColor" opacity=".45"/>`,
  },
  reply: { name: 'Reply', draw: (h) => h.g('M9.5 5.5 3.5 11l6 5.5V13c5 0 8.5 1.4 11 5.5-.6-5.6-4-9.6-11-10Z') },
  forward: { name: 'Forward', draw: (h) => h.g('M14.5 5.5 20.5 11l-6 5.5V13c-5 0-8.5 1.4-11 5.5.6-5.6 4-9.6 11-10Z') },
} satisfies Record<string, LineDef>;

/** The kinds of care. */
export const HARBOUR_CARE = {
  school: {
    name: 'School',
    draw: (h) => h.g('M3 11 12 5.6 21 11v9.5H3Z') + h.i('M12 5.6V2.4', 1.6) + solid('M12 2.4h3.6l-.9 1.1.9 1.1H12Z', 'lt') + h.g(circle(12, 11.6, 1.9)) + solid('M10.4 20.5v-3.4a1.6 1.6 0 0 1 3.2 0v3.4Z', 'door'),
  },
  blocks: {
    name: 'Pre-school',
    draw: (h) => h.g(rr(2.8, 12.4, 8.2, 8.2, 1.8)) + h.g(rr(13, 12.4, 8.2, 8.2, 1.8)) + `<g class="lt">${h.g(rr(7.9, 3.4, 8.2, 8.2, 1.8))}</g>` + dot(6.9, 16.5, 1.3) + solid('M15.4 18.4 17.1 14.6 18.8 18.4Z'),
  },
  pram: {
    name: 'Daycare',
    draw: (h) => h.g('M4.5 10.5a7.5 7.5 0 0 1 7.5-7.5v7.5Z') + h.g('M3.5 10.5h15a5.5 5.5 0 0 1-5.5 5.5H9a5.5 5.5 0 0 1-5.5-5.5Z') + h.i('M18.5 10.5 20.6 6', 1.7, 'lt') + h.g(circle(7.6, 19.2, 2)) + h.g(circle(15.4, 19.2, 2)),
  },
  bag: {
    name: 'After-school care',
    draw: (h) => h.i('M9 6V4.6A1.6 1.6 0 0 1 10.6 3h2.8A1.6 1.6 0 0 1 15 4.6V6', 1.7) + h.g(rr(4.5, 6, 15, 15.5, 4.4)) + `<g class="lt">${h.g(rr(8, 13.2, 8, 5.4, 1.6))}</g>` + h.i('M8.2 9.6h7.6', 1.5),
  },
  armchair: {
    name: 'At ours',
    draw: (h) => h.g('M6.2 11.5V7.4a3 3 0 0 1 3-3h5.6a3 3 0 0 1 3 3v4.1Z') + h.g(rr(5.4, 11.2, 13.2, 5.4, 2)) + h.g(rr(2.4, 9.8, 4.2, 8.4, 2.1)) + h.g(rr(17.4, 9.8, 4.2, 8.4, 2.1)) + h.i('M5.6 18.4v2.4M18.4 18.4v2.4', 1.7),
  },
  cottage: {
    name: 'Cottage',
    draw: (h) => h.g(rr(15, 3.6, 2.8, 5, 0.7)) + h.g('M3.2 11.4 12 4.2l8.8 7.2v8.8a1.6 1.6 0 0 1-1.6 1.6H4.8a1.6 1.6 0 0 1-1.6-1.6Z') + `<g class="day">${solid('M12 18.4c-1.3-1-2.8-2-2.8-3.3a1.4 1.4 0 0 1 2.8-.5 1.4 1.4 0 0 1 2.8.5c0 1.3-1.5 2.3-2.8 3.3Z')}</g>`,
  },
  swap: { name: 'Swap', draw: (h) => `<g class="lt">${h.i('M4 8.5h14.5M15 5l3.5 3.5L15 12', 1.8)}</g>` + h.i('M20 15.5H5.5M9 12l-3.5 3.5L9 19', 1.8) },
  sick: { name: 'Sick', draw: (h) => h.g('M14 13.8V5.2a2 2 0 0 0-4 0v8.6a4.2 4.2 0 1 0 4 0Z') + dot(12, 17.2, 2, 'day') + h.i('M12 15.2V9', 1.8) },
  handoff: {
    name: 'Handoff',
    draw: (h) => h.g(circle(7, 6.5, 2.6)) + h.g(circle(17, 6.5, 2.6)) + h.g('M2.8 16a4.2 4.2 0 0 1 8.4 0v1H2.8Z') + h.g('M12.8 16a4.2 4.2 0 0 1 8.4 0v1h-8.4Z') + `<g class="lt">${h.i('M8.6 20.6h6.8M13.2 18.6l2.2 2-2.2 2', 1.6)}</g>`,
  },
  hours: { name: 'Hours', draw: (h) => h.g(circle(12, 12.8, 8.4)) + h.i('M12 8v4.8l3 1.8', 1.8, 'hands vb') + h.i('M9.6 2.6h4.8', 1.8) },
  sun: { name: 'Sun', draw: (h) => `<g class="rays vb">${h.i(RAYS, 1.8)}</g>` + h.g(circle(12, 12, 4.8)) },
  euro: { name: 'Costs', draw: (h) => h.g(circle(12, 12, 9)) + h.i('M15.2 8.6a4.4 4.4 0 1 0 0 6.8M7 10.8h6M7 13.2h6', 1.6) },
  closed: { name: 'Closed', draw: (h) => h.g(rr(3.5, 4.5, 17, 15, 3)) + h.i('M8.6 9.6l6.8 6.8M15.4 9.6l-6.8 6.8', 1.8, 'lt') },
  checkin: { name: 'Check-in', draw: (h) => h.g(circle(12, 12, 9)) + h.i('M8 12.4l2.7 2.7L16.2 9.6', 2, 'lt') },
} satisfies Record<string, LineDef>;

/** Every drawing Harbour adds, by name. Kept at its exact type so `registerLineIcons` rejects, at compile time, a name Frameer draws. */
export const HARBOUR_ICONS = { ...HARBOUR_SECTIONS, ...HARBOUR_SETUP, ...HARBOUR_ACCOUNTS, ...HARBOUR_CARE, ...LINE_ICONS };

let registered = false;

/** Registers Harbour's line icons with Frameer's line kit. Call it once before the first icon renders; calling it again does nothing. */
export function registerHarbourIcons(): void {
  if (registered) return;
  registered = true;
  registerLineIcons(HARBOUR_ICONS);
}

declare module '@frameer/icons/line' {
  // eslint-disable-next-line @typescript-eslint/no-empty-object-type
  interface ExtraLineNames extends Record<keyof typeof HARBOUR_SECTIONS | keyof typeof HARBOUR_SETUP | keyof typeof HARBOUR_ACCOUNTS | keyof typeof HARBOUR_CARE, true> {}
}

