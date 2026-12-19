/**
 * @file mailColors.ts
 * @description The colours a person can give the words of a mail: eight for text and eight for a highlight, and "Automatic" (none, so the reader's own). These are mail content colours, not interface colours: they are written into the mail as hex values in inline styles, because a mail client knows nothing of Harbour's tokens and may be light or dark, so they are fixed hex values here, in one place, and the design-token rule (no new hex in components) is for the interface. They are chosen to read on white and on dark paper: text colours that are not near black or near white (a mail client draws those by itself, and the compose set does not keep them), highlights that are soft enough to read black or white text on.
 * Used by: the colour menu of the compose toolbar.
 */

export interface MailColor {
  /** What the swatch is called (its accessible name). */
  name: string;
  /** "#rrggbb" in lower case, as the compose set writes it. */
  hex: string;
}

export const TEXT_COLORS: readonly MailColor[] = [
  { name: 'Red', hex: '#c5221f' },
  { name: 'Orange', hex: '#d56e0c' },
  { name: 'Green', hex: '#188038' },
  { name: 'Teal', hex: '#0b7a75' },
  { name: 'Blue', hex: '#1a73e8' },
  { name: 'Purple', hex: '#8430ce' },
  { name: 'Pink', hex: '#d01884' },
  { name: 'Grey', hex: '#5f6368' },
];

export const HIGHLIGHT_COLORS: readonly MailColor[] = [
  { name: 'Yellow', hex: '#fff475' },
  { name: 'Green', hex: '#ccff90' },
  { name: 'Teal', hex: '#a7ffeb' },
  { name: 'Blue', hex: '#aecbfa' },
  { name: 'Purple', hex: '#d7aefb' },
  { name: 'Pink', hex: '#fdcfe8' },
  { name: 'Orange', hex: '#fbcb9a' },
  { name: 'Grey', hex: '#e0e0e0' },
];
