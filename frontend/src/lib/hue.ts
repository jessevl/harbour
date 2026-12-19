/**
 * @file hue.ts
 * @description The CSS variables of a hue: fill, stroke, ink and mark (styles/hues.css). A person's colour is always one of the ten hues, never coral.
 *
 * Used by: the person avatar, the sign-in art and the people screens.
 */
import type { Hue } from '@/api';

export type HueStep = 'fill' | 'stroke' | 'ink' | 'mark';

/** `var(--hue-blue-fill)` and so on. */
export function hueVar(hue: Hue, step: HueStep): string {
  return `var(--hue-${hue}-${step})`;
}
