/**
 * @file paneWidths.test.ts
 * @description The resizable columns' widths: unset until dragged (the layout's default), kept in whole pixels per column on this device, forgotten by a reset, each within its own bounds; one pane width for every section.
 * @vitest-environment jsdom
 */
import { act, renderHook } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import { useSettingsStore } from '@/stores/settingsStore';
import { PANE_LIMITS, usePaneResize, usePaneWidth } from './paneWidths';

beforeEach(() => useSettingsStore.setState({ paneWidths: {} }));

describe('pane widths', () => {
  it('are unset until the person drags a divider, then kept per column', () => {
    const pane = renderHook(() => usePaneWidth('pane'));
    const list = renderHook(() => usePaneWidth('mailList'));
    expect(pane.result.current).toBeNull();
    const resize = renderHook(() => usePaneResize('pane', 'Pane width')).result.current;
    act(() => resize.onChange(287.6));
    expect(pane.result.current).toBe(288);
    expect(list.result.current).toBeNull();
    act(() => resize.onReset());
    expect(pane.result.current).toBeNull();
  });
  it('give each divider its label and bounds', () => {
    const panel = renderHook(() => usePaneResize('panel', 'Side panel width')).result.current;
    expect(panel).toMatchObject({ label: 'Side panel width', min: PANE_LIMITS.panel.min, max: PANE_LIMITS.panel.max });
    expect(PANE_LIMITS.pane.min).toBeLessThan(230);
    expect(PANE_LIMITS.panel.min).toBeLessThanOrEqual(340);
    expect(PANE_LIMITS.mailList.min).toBeLessThanOrEqual(440);
  });
});
