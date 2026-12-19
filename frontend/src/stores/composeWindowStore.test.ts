/**
 * @file composeWindowStore.test.ts
 * @description The compose window's rules: one window (a new mail brings it forward), minimise and restore, close, and the window and the inline reply replacing each other, the window coming back when the reply that folded it ends.
 */
import { beforeEach, describe, expect, it } from 'vitest';
import { useComposeWindowStore } from './composeWindowStore';

const store = () => useComposeWindowStore.getState();

describe('composeWindowStore', () => {
  beforeEach(() => useComposeWindowStore.setState({ draft: null, minimised: false, inline: null, foldedByInline: false, focusSeq: 0 }));

  it('holds one window: a second draft replaces the first and opens restored', () => {
    store().openWindow('a');
    store().setMinimised(true);
    store().openWindow('b');
    expect(store().draft).toBe('b');
    expect(store().minimised).toBe(false);
  });

  it('minimises and restores only a window that exists', () => {
    store().setMinimised(true);
    expect(store().minimised).toBe(false);
    store().openWindow('a');
    store().setMinimised(true);
    expect(store().minimised).toBe(true);
    store().setMinimised(false);
    expect(store().minimised).toBe(false);
  });

  it('closes the window and forgets that it was minimised', () => {
    store().openWindow('a');
    store().setMinimised(true);
    store().closeWindow();
    expect(store().draft).toBeNull();
    expect(store().minimised).toBe(false);
  });

  it('minimises the open window for an inline reply and keeps its draft', () => {
    store().openWindow('a');
    store().openInline({ thread: 't', draft: 'r' });
    expect(store().draft).toBe('a');
    expect(store().minimised).toBe(true);
    expect(store().inline).toEqual({ thread: 't', draft: 'r' });
    store().closeInline();
    expect(store().draft).toBe('a');
    expect(store().minimised).toBe(false);
  });

  it('leaves a window the person had minimised minimised after the reply', () => {
    store().openWindow('a');
    store().setMinimised(true);
    store().openInline({ thread: 't', draft: 'r' });
    store().closeInline();
    expect(store().minimised).toBe(true);
  });

  it('brings the open window forward instead of making a second, ending an inline reply', () => {
    expect(store().focusWindow()).toBe(false);
    store().openWindow('a');
    store().openInline({ thread: 't', draft: 'r' });
    const seq = store().focusSeq;
    expect(store().focusWindow()).toBe(true);
    expect(store().draft).toBe('a');
    expect(store().minimised).toBe(false);
    expect(store().inline).toBeNull();
    expect(store().focusSeq).toBe(seq + 1);
  });

  it('starts an inline reply with no window without making one', () => {
    store().openInline({ thread: 't', draft: 'r' });
    expect(store().draft).toBeNull();
    expect(store().minimised).toBe(false);
  });

  it('ends the inline reply when a window opens', () => {
    store().openInline({ thread: 't', draft: 'r' });
    store().openWindow('b');
    expect(store().inline).toBeNull();
    expect(store().draft).toBe('b');
  });
});
