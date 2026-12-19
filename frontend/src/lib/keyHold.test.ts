/**
 * @file keyHold.test.ts
 * @vitest-environment jsdom
 * @description The key hold: printable keys typed between the request to write and the editor's focus are kept and kept from the shortcuts; Backspace edits them; another key or a field ends the hold.
 */
import { afterEach, describe, expect, it, vi } from 'vitest';
import { holdKeys, keysHeld, releaseKeys } from './keyHold';

const press = (key: string, target: EventTarget = document.body, init: KeyboardEventInit = {}) => {
  const event = new KeyboardEvent('keydown', { key, bubbles: true, cancelable: true, ...init });
  target.dispatchEvent(event);
  return event;
};

afterEach(() => {
  releaseKeys();
  vi.useRealTimers();
});

describe('holding keys', () => {
  it('keeps typed words from the shortcuts and hands them over on release', () => {
    const seen = vi.fn();
    window.addEventListener('keydown', seen);
    holdKeys();
    for (const k of 'Hello') expect(press(k).defaultPrevented).toBe(true);
    press('x');
    press('Backspace');
    expect(seen).not.toHaveBeenCalled();
    expect(releaseKeys()).toBe('Hello');
    expect(keysHeld()).toBe(false);
    press('e');
    expect(seen).toHaveBeenCalledTimes(1);
    window.removeEventListener('keydown', seen);
  });

  it('ends on a key that is not text and drops what was kept', () => {
    holdKeys();
    press('h');
    press('Escape');
    expect(keysHeld()).toBe(false);
    expect(releaseKeys()).toBe('');
  });

  it('ends when the person is already in a field, and lets that key through', () => {
    const input = document.createElement('input');
    document.body.append(input);
    holdKeys();
    expect(press('a', input).defaultPrevented).toBe(false);
    expect(keysHeld()).toBe(false);
    input.remove();
  });

  it('keeps a key that reaches a field while words are kept, after them, so nothing lands out of order', () => {
    const field = document.createElement('div');
    field.contentEditable = 'true';
    document.body.appendChild(field);
    holdKeys();
    press('H');
    expect(press('i', field).defaultPrevented).toBe(true);
    expect(keysHeld()).toBe(true);
    expect(releaseKeys()).toBe('Hi');
    field.remove();
  });

  it('ends on a click or tap and drops what was kept', () => {
    holdKeys();
    press('H');
    document.body.dispatchEvent(new Event('pointerdown', { bubbles: true }));
    expect(keysHeld()).toBe(false);
    expect(releaseKeys()).toBe('');
  });

  it('lets go after four seconds', () => {
    vi.useFakeTimers();
    holdKeys();
    vi.advanceTimersByTime(4100);
    expect(keysHeld()).toBe(false);
  });
});
