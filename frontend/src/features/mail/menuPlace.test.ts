/**
 * @file menuPlace.test.ts
 * @description A Dropdown menu opens under its button with the room below as its most height, or above it (the selection pill) with the room above, right-aligned with the button and kept 8 px from the window's edge.
 */
import { describe, expect, it } from 'vitest';
import { menuPlace } from './menuPlace';

const view = { width: 1200, height: 800 };

describe('menuPlace', () => {
  it('puts the menu under the button, as tall as the room below', () => {
    expect(menuPlace({ top: 40, bottom: 76, right: 1000 }, false, view)).toEqual({ top: 80, right: 200, maxHeight: 712 });
  });

  it('puts the menu above a button at the foot of the screen, as tall as the room above', () => {
    expect(menuPlace({ top: 740, bottom: 776, right: 700 }, true, view)).toEqual({ bottom: 64, right: 500, maxHeight: 728 });
  });

  it('keeps 8 px from the right edge and never goes below 120 px tall', () => {
    expect(menuPlace({ top: 40, bottom: 76, right: 1199 }, false, view)).toEqual({ top: 80, right: 8, maxHeight: 712 });
    expect(menuPlace({ top: 60, bottom: 96, right: 700 }, true, view)).toEqual({ bottom: 744, right: 500, maxHeight: 120 });
  });
});
