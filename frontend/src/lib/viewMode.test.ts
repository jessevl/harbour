/**
 * @file viewMode.test.ts
 * @description The one-click work view: Everything, Mine, Work and Custom as functions of the switches.
 */
import { describe, expect, it } from 'vitest';
import { applyViewMode, DEFAULT_TOGGLES, viewMode } from './calendarFilter';

const others = ['mila', 'tim'];

describe('viewMode', () => {
  it('reads the defaults as Everything', () => {
    expect(viewMode(DEFAULT_TOGGLES, others)).toBe('everything');
  });
  it('Mine hides the others, Everyone, handoffs and the band, and turns work on', () => {
    const mine = applyViewMode(DEFAULT_TOGGLES, 'mine', others);
    expect(mine).toMatchObject({ hiddenPeople: others, everyone: false, handoffs: false, band: false, work: true });
    expect(viewMode(mine, others)).toBe('mine');
  });
  it('Work is Mine without the Family calendars, and Mine and Work are told apart', () => {
    const work = applyViewMode(DEFAULT_TOGGLES, 'work', others);
    expect(work).toMatchObject({ hiddenPeople: others, everyone: false, handoffs: false, band: false, work: true, family: false });
    expect(viewMode(work, others)).toBe('work');
    expect(viewMode(applyViewMode(work, 'mine', others), others)).toBe('mine');
    expect(viewMode(applyViewMode(work, 'everything', others), others)).toBe('everything');
    expect(viewMode({ ...work, work: false }, others)).toBe('custom');
  });
  it('a switch changed by hand makes it Custom', () => {
    const mine = applyViewMode(DEFAULT_TOGGLES, 'mine', others);
    expect(viewMode({ ...mine, band: true }, others)).toBe('custom');
    expect(viewMode({ ...DEFAULT_TOGGLES, everyone: false }, others)).toBe('custom');
  });
  it('Custom leaves the switches alone and Everything restores them', () => {
    const mine = applyViewMode(DEFAULT_TOGGLES, 'mine', others);
    expect(applyViewMode(mine, 'custom', others)).toBe(mine);
    expect(viewMode(applyViewMode(mine, 'everything', others), others)).toBe('everything');
  });
});
