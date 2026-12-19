/**
 * @file hues.ts
 * @description The few muted hues the clay pictures tint their greys with (water, roofs, doors, a lawn). They are artwork data, not UI colors: a picture only ever pulls a clay grey part of the way toward one, so the tint follows light and dark mode with the grey. Coral is not among them; it comes from the palette and marks one detail per picture.
 * Used by: objects.ts, the sync buoy.
 */
import { mix } from '@frameer/icons/palette';
import type { ClayPalette } from '@frameer/clay/clay';

export const HUES = {
  brown: '#A0714F',
  yellow: '#C99A06',
  green: '#3E9A5B',
  teal: '#2A9690',
  blue: '#3F7FD1',
} as const;

export type Hue = keyof typeof HUES;

/** A clay tint of a hue: the grey of the palette (step 2) pulled toward the hue. */
export function clayHue(pal: ClayPalette, hue: Hue, t = 0.5): string {
  return mix(pal.g[2], HUES[hue], t);
}
