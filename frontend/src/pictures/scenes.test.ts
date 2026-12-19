/**
 * @file scenes.test.ts
 * @description The section scenes draw on the clay kit and fit an outline: each scene runs against a recording stand-in, so the test needs no canvas.
 * Used by: the test run.
 */
import { describe, expect, it } from 'vitest';
import { Clay, type ClayPalette } from '@frameer/clay/clay';
import { paletteFrom } from '@frameer/clay/clayPalette';
import { outlineOf } from '@frameer/clay/fit';
import { PICTURE_SECTIONS, SCENES } from './scenes';

const TOKENS: Record<string, string> = {
  '--clay-0': '#FFFFFF', '--clay-1': '#F7F5F2', '--clay-2': '#EDEAE5', '--clay-3': '#E0DBD3', '--clay-4': '#CAC3B9', '--clay-5': '#A39C92', '--clay-6': '#77716A', '--clay-7': '#4A4642', '--clay-8': '#2A2725',
  '--coral': '#E8705F', '--clay-coral-light': '#F4A595', '--coral-strong': '#B9432F', '--clay-shade': '60,40,20', '--clay-warm': '255,176,128',
};
const pal: ClayPalette = paletteFrom((name) => TOKENS[name] ?? '', false);

describe('section pictures', () => {
  it.each(PICTURE_SECTIONS)('%s has an outline with area', (section) => {
    const o = outlineOf((K: Clay) => SCENES[section](K), pal);
    expect(o.x1 - o.x0).toBeGreaterThan(0.5);
    expect(o.y1 - o.y0).toBeGreaterThan(0.5);
  });
});
