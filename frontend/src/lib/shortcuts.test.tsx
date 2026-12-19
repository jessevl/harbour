/**
 * @file shortcuts.test.tsx
 * @description The keymap rules: a pending g takes the next key, nothing fires while typing or inside menus and grids, r replies to the sender, no key is used twice in a scope, and the shortcut list shows the keymap.
 */
import { render, renderHook, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ShortcutList } from '@frameer/components';
import type { KeyInput } from '@frameer/lib/shortcuts';
import { KEYMAP, SHORTCUT_ROWS, shortcuts, useShortcut } from './shortcuts';

const { resolve } = shortcuts;

const ALL = new Set(KEYMAP.map((s) => s.id));

function key(k: string, extra: Partial<KeyInput> = {}): KeyInput {
  return { key: k, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, defaultPrevented: false, target: document.body, ...extra };
}

afterEach(() => {
  document.body.innerHTML = '';
});

describe('resolve', () => {
  it('runs a single key whose handler exists, and nothing else', () => {
    expect(resolve(key('e'), { pending: false, active: ALL })).toEqual({ kind: 'run', id: 'mail.archive' });
    expect(resolve(key('e'), { pending: false, active: new Set() })).toEqual({ kind: 'none' });
  });

  it('g m jumps to Mail, and g with a key no section has does nothing', () => {
    expect(resolve(key('g'), { pending: false, active: ALL })).toEqual({ kind: 'pending' });
    expect(resolve(key('m'), { pending: true, active: ALL })).toEqual({ kind: 'run', id: 'go.m' });
    expect(resolve(key('e'), { pending: true, active: ALL })).toEqual({ kind: 'none' });
    expect(resolve(key('r'), { pending: true, active: ALL })).toEqual({ kind: 'none' });
  });

  it('r replies to the sender and a to all', () => {
    expect(resolve(key('r'), { pending: false, active: ALL })).toEqual({ kind: 'run', id: 'mail.reply' });
    expect(resolve(key('a'), { pending: false, active: ALL })).toEqual({ kind: 'run', id: 'mail.replyAll' });
  });

  it('c writes a mail from anywhere, and g c still goes to the Calendar', () => {
    expect(KEYMAP.find((k) => k.id === 'compose.new')?.scope).toBe('global');
    expect(resolve(key('c'), { pending: false, active: new Set(['compose.new']) })).toEqual({ kind: 'run', id: 'compose.new' });
    expect(resolve(key('c'), { pending: true, active: ALL })).toEqual({ kind: 'run', id: 'go.c' });
    const dialog = document.body.appendChild(document.createElement('div'));
    dialog.setAttribute('role', 'dialog');
    const inner = dialog.appendChild(document.createElement('button'));
    expect(resolve(key('c', { target: inner }), { pending: false, active: ALL })).toEqual({ kind: 'none' });
  });

  it('Ctrl or Cmd + K opens the palette, also from a plain field, but not from a dialog or an editor', () => {
    const state = { pending: false, active: ALL };
    expect(resolve(key('k', { ctrlKey: true }), state)).toEqual({ kind: 'run', id: 'palette' });
    expect(resolve(key('k', { metaKey: true }), state)).toEqual({ kind: 'run', id: 'palette' });
    const input = document.body.appendChild(document.createElement('input'));
    expect(resolve(key('k', { ctrlKey: true, target: input }), state)).toEqual({ kind: 'run', id: 'palette' });
    expect(resolve(key('k', { ctrlKey: true, target: input }), { pending: false, active: new Set() })).toEqual({ kind: 'none' });
    expect(resolve(key('k'), state)).toEqual({ kind: 'run', id: 'mail.prev' });
    const dialog = document.body.appendChild(document.createElement('div'));
    dialog.setAttribute('role', 'dialog');
    expect(resolve(key('k', { ctrlKey: true, target: dialog.appendChild(document.createElement('input')) }), state)).toEqual({ kind: 'none' });
    const editor = document.body.appendChild(document.createElement('div'));
    Object.defineProperty(editor, 'isContentEditable', { value: true });
    expect(resolve(key('k', { ctrlKey: true, target: editor }), state)).toEqual({ kind: 'none' });
  });

  it('does nothing while typing', () => {
    const input = document.body.appendChild(document.createElement('input'));
    expect(resolve(key('c', { target: input }), { pending: false, active: ALL })).toEqual({ kind: 'none' });
  });

  it.each(['dialog', 'menu', 'grid', 'listbox', 'slider'])('does nothing inside a %s', (role) => {
    const el = document.body.appendChild(document.createElement('div'));
    el.setAttribute('role', role);
    const inner = el.appendChild(document.createElement('button'));
    expect(resolve(key('ArrowLeft', { target: inner }), { pending: false, active: ALL })).toEqual({ kind: 'none' });
  });

  it('does nothing on an event block, with a modifier, when prevented, or for Shift+arrows', () => {
    const block = document.body.appendChild(document.createElement('div'));
    block.setAttribute('data-key', 'x');
    const s = { pending: false, active: ALL };
    expect(resolve(key('n', { target: block }), s).kind).toBe('none');
    expect(resolve(key('n', { ctrlKey: true }), s).kind).toBe('none');
    expect(resolve(key('n', { metaKey: true }), s).kind).toBe('none');
    expect(resolve(key('n', { altKey: true }), s).kind).toBe('none');
    expect(resolve(key('n', { defaultPrevented: true }), s).kind).toBe('none');
    expect(resolve(key('ArrowRight', { shiftKey: true }), s).kind).toBe('none');
    expect(resolve(key('ArrowRight'), s).kind).toBe('run');
  });

  it('uses no key twice in a scope, and no id twice', () => {
    const seen = new Set<string>();
    for (const s of KEYMAP) {
      const k = `${s.scope}:${s.mod ? 'mod+' : ''}${s.keys.join(' ')}`;
      expect(seen.has(k)).toBe(false);
      seen.add(k);
    }
    expect(new Set(KEYMAP.map((s) => s.id)).size).toBe(KEYMAP.length);
  });

  it('keeps single keys apart across scopes that can be open together', () => {
    const singles = KEYMAP.filter((s) => s.keys.length === 1 && s.scope !== 'calendar' && !s.mod).map((s) => s.keys[0]);
    expect(new Set(singles).size).toBe(singles.length);
  });
});

describe('the selection keys', () => {
  const mail = { pending: false, active: ALL };

  it('x selects, Shift+x selects a range, Escape clears, b snoozes and / searches', () => {
    expect(resolve(key('x'), mail)).toEqual({ kind: 'run', id: 'mail.select' });
    expect(resolve(key('X', { shiftKey: true }), mail)).toEqual({ kind: 'run', id: 'mail.selectRange' });
    expect(resolve(key('Escape'), mail)).toEqual({ kind: 'run', id: 'mail.clearSelection' });
    expect(resolve(key('b'), mail)).toEqual({ kind: 'run', id: 'mail.snooze' });
    expect(resolve(key('/'), mail)).toEqual({ kind: 'run', id: 'mail.search' });
  });

  it('Ctrl or Cmd with A selects everything, and no other key fires with a modifier', () => {
    expect(resolve(key('a', { ctrlKey: true }), mail)).toEqual({ kind: 'run', id: 'mail.selectAll' });
    expect(resolve(key('a', { metaKey: true }), mail)).toEqual({ kind: 'run', id: 'mail.selectAll' });
    expect(resolve(key('e', { ctrlKey: true }), mail).kind).toBe('none');
    expect(resolve(key('a', { altKey: true }), mail).kind).toBe('none');
    // A plain a still replies to all.
    expect(resolve(key('a'), mail)).toEqual({ kind: 'run', id: 'mail.replyAll' });
  });

  it('works with the focus on a checkbox, as it is after a click on a row checkbox', () => {
    const box = document.body.appendChild(document.createElement('input'));
    box.type = 'checkbox';
    expect(resolve(key('Escape', { target: box }), mail)).toEqual({ kind: 'run', id: 'mail.clearSelection' });
    expect(resolve(key('x', { target: box }), mail)).toEqual({ kind: 'run', id: 'mail.select' });
  });

  it('leaves Ctrl+A to a text field, and does nothing without a handler', () => {
    const input = document.body.appendChild(document.createElement('input'));
    expect(resolve(key('a', { ctrlKey: true, target: input }), mail).kind).toBe('none');
    expect(resolve(key('a', { ctrlKey: true }), { pending: false, active: new Set() }).kind).toBe('none');
  });
});

describe('the dispatcher', () => {
  it('runs a registered handler, and g c does not reach the compose handler', () => {
    const compose = vi.fn();
    const go = vi.fn();
    renderHook(() => {
      shortcuts.useListener();
      useShortcut('compose.new', compose);
      useShortcut('go.c', () => go('/calendar'));
    });
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'c' }));
    expect(compose).toHaveBeenCalledTimes(1);
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'g' }));
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'c' }));
    expect(compose).toHaveBeenCalledTimes(1);
    expect(go).toHaveBeenCalledWith('/calendar');
  });
});

describe('ShortcutList', () => {
  it('shows every keymap label', () => {
    render(<ShortcutList rows={SHORTCUT_ROWS} />);
    for (const s of KEYMAP) expect(screen.getByText(s.label)).toBeTruthy();
    expect(screen.getByText('Show or hide the pane')).toBeTruthy();
  });
});
