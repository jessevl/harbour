/**
 * @file sectionDrawings.ts
 * @description The rail sections' line drawings (Mail as `letter`, Calendar, Contacts, Family) and the small helpers the other Harbour icons share. Kept apart from harbourIcons.ts with only relative imports, so Node can load it: scripts/render-app-icons.mjs draws the PWA shortcut icons from these.
 * Used by: harbourIcons.ts, scripts/render-app-icons.mjs.
 */
import { rr } from '../../frameer/src/icons/glass.ts';
import type { LineDef } from '../../frameer/src/icons/line.ts';

/** A circle as a closed path, so `h.g` can fill, tint and outline it. */
export const circle = (cx: number, cy: number, r: number) => `M${cx - r},${cy}a${r},${r} 0 1 0 ${2 * r},0a${r},${r} 0 1 0 ${-2 * r},0Z`;
/** A solid currentColor shape, the darkest part of a drawing. */
export const solid = (d: string, cls = '') => `<path${cls ? ` class="${cls}"` : ''} d="${d}" fill="currentColor"/>`;
export const dot = (cx: number, cy: number, r: number, cls = '') => `<circle${cls ? ` class="${cls}"` : ''} cx="${cx}" cy="${cy}" r="${r}" fill="currentColor"/>`;

const HOUSE = 'M3 10a2 2 0 0 1 .709-1.528l7-6a2 2 0 0 1 2.582 0l7 6A2 2 0 0 1 21 10v9a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z';
const HEART = 'M12 13.2c-1.2-1-2.6-1.9-2.6-3.1a1.3 1.3 0 0 1 2.6-.5 1.3 1.3 0 0 1 2.6.5c0 1.2-1.4 2.1-2.6 3.1Z';
export const RAYS = 'M12 2.2v2M12 19.8v2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M2.2 12h2M19.8 12h2M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4';

export const HARBOUR_SECTIONS = {
  // The Mail section's own drawing (a letter rising from its envelope); Frameer's `mail` is the plain envelope, for writing to someone.
  letter: {
    name: 'Mail',
    draw: (h) => `<g class="lt">${h.g(rr(6, 2.6, 12, 10, 1.8))}${h.i('M8.8 6h6.4M8.8 8.8h4', 1.5)}</g>` + h.g('M3 10.2 12 15.6l9-5.4v8a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 18.2Z') + h.i('M3.6 19.6l6.4-5.2M20.4 19.6 14 14.4', 1.4),
  },
  // Frameer has no plain calendar (its Upcoming is this drawing under another name).
  calendar: {
    name: 'Calendar',
    draw: (h) =>
      h.g(rr(3, 4.5, 18, 16.5, 3.2)) +
      solid('M6.2 4.5h11.6a3.2 3.2 0 0 1 3.2 3.2V10H3V7.7a3.2 3.2 0 0 1 3.2-3.2Z') +
      h.i('M8 2.6v3.4M16 2.6v3.4') +
      ([[8, 14], [12, 14], [16, 14], [8, 17.4], [12, 17.4]] as const).map(([x, y]) => `<circle cx="${x}" cy="${y}" r="1.15" fill="${h.soft}"/>`).join('') +
      dot(16, 17.4, 1.6, 'day'),
  },
  contacts: {
    name: 'Contacts',
    draw: (h) => h.g(rr(3, 4, 18, 16, 3.4)) + `<g class="hd">${h.g(circle(9, 10.4, 2.5))}${h.i('M5.4 16.8a3.6 3.6 0 0 1 7.2 0', 1.7)}</g>` + h.i('M15 9.6h3.2', 1.6, 'r1') + h.i('M15 12.8h3.2', 1.6, 'r2') + h.i('M15 16h2', 1.6, 'r3'),
  },
  family: {
    name: 'Family',
    draw: (h) => h.g(HOUSE) + solid('M10 20.6v-4.6a1 1 0 0 1 1-1h2a1 1 0 0 1 1 1v4.6Z', 'door') + `<g class="day">${solid(HEART)}</g>`,
  },
} satisfies Record<string, LineDef>;
