/**
 * @file render-app-icons.mjs
 * @description Writes the app icon files in public/icons from Frameer's suite marks (icons/suiteMark.ts, the file list in icons/suiteIconFiles.ts): the SVGs, the adaptive favicon, the PNGs the manifest and the home screen use (coral tile at 16 px, white card at 32 and 48, the home-screen tile from 72), and the shortcut icons of the four sections (Mail, Calendar, Contacts, Family). The output is committed; rerun it after changing the marks.
 *
 * Usage: npm run icons
 * The kit is plain TypeScript with relative imports only, so Node (24+) loads it directly.
 *
 * Files written (public/icons): favicon.svg, favicon.png, app-icon.svg, app-icon-no-backdrop.svg, app-icon-maskable.svg, app-icon-small.svg, app-icon-rail.svg, app-icon-outline.svg,
 * icon-16.png, icon-32.png, icon-48.png, icon-72/96/128/144/152/167/180/192/384/512.png, icon-no-backdrop-192/512.png, icon-maskable-192/512.png, icon-dark-192/512.png,
 * shortcut-mail.png, shortcut-calendar.png, shortcut-contacts.png, shortcut-family.png.
 */
import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import sharp from 'sharp';
import { suiteIconPngs, suiteIconSvgs } from '../frameer/src/icons/suiteIconFiles.ts';
import { HARBOUR_SECTIONS } from '../src/icons/sectionDrawings.ts';
import { lineMarkup, registerLineIcons } from '../frameer/src/icons/line.ts';

const OUT = join(dirname(fileURLToPath(import.meta.url)), '../public/icons');
// The manifest shortcuts' file names and the drawings they show (the Mail section's drawing is `letter`).
const SHORTCUTS = { mail: 'letter', calendar: 'calendar', contacts: 'contacts', family: 'family' };

/** A section's line icon in coral on a cream tile. The renderer has no CSS variables, so the icon's paints are resolved here. */
function shortcutSvg(name) {
  const { inner } = lineMarkup(name, `s${name}`, 24);
  const resolved = inner
    .replace(/var\(--icon-bg, var\(--paper\)\)/g, '#FFF7F1')
    .replace(/var\(--coral-strong\)/g, '#B9432F')
    .replace(/var\(--coral\)/g, '#E8705F')
    .replace(/currentColor/g, '#B9432F');
  return `<svg xmlns="http://www.w3.org/2000/svg" width="512" height="512" viewBox="0 0 512 512"><rect width="512" height="512" rx="116" fill="#FCEDE3"/><g transform="translate(256 256) scale(14) translate(-12 -12)" fill="none">${resolved}</g></svg>`;
}

async function png(svg, size, file) {
  await sharp(Buffer.from(svg), { density: 384 }).resize(size, size).png().toFile(join(OUT, file));
  console.log(`wrote ${file}`);
}

mkdirSync(OUT, { recursive: true });
for (const [name, svg] of Object.entries(suiteIconSvgs('harbour'))) writeFileSync(join(OUT, name), svg);
for (const [file, svg, size] of suiteIconPngs('harbour')) await png(svg, size, file);
// The card without the backdrop, for the manifest's `any` icons (Windows shows them as they are).
for (const size of [192, 512]) await png(suiteIconSvgs('harbour')['app-icon-no-backdrop.svg'], size, `icon-no-backdrop-${size}.png`);

// The sections' icons, for the manifest's shortcuts.
registerLineIcons(HARBOUR_SECTIONS);
for (const [file, name] of Object.entries(SHORTCUTS)) await png(shortcutSvg(name), 192, `shortcut-${file}.png`);
console.log('Done.');
