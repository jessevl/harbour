/**
 * @file KeyboardCatch.test.tsx
 * @description The aid after a rich editor: on Android an invisible editable catch follows the editor directly (hidden from assistive technology, out of the Tab order, refusing typing, handing a focus back to the editor), and nothing on other platforms; the editor is marked `data-has-text` while its page text is not empty, so a word still being composed hides the placeholder.
 */
import { act, render } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { createEditor, type Descendant } from 'slate';
import { Editable, ReactEditor, Slate, withReact } from 'slate-react';
import { KeyboardCatch } from './KeyboardCatch';

const platform = vi.hoisted(() => ({ android: false }));
vi.mock('slate-dom', async (original) => ({
  ...(await original<typeof import('slate-dom')>()),
  get IS_ANDROID() {
    return platform.android;
  },
}));

const empty: Descendant[] = [{ type: 'paragraph', children: [{ text: '' }] }];

function mount() {
  const editor = withReact(createEditor());
  render(
    <Slate editor={editor} initialValue={empty}>
      <Editable placeholder="Write your message" data-testid="body" />
      <KeyboardCatch />
    </Slate>,
  );
  const root = document.querySelector<HTMLElement>('[data-testid="body"]');
  if (!root) throw new Error('no editor');
  return { editor, root };
}

afterEach(() => {
  platform.android = false;
});

describe('KeyboardCatch', () => {
  it('adds nothing on a platform other than Android', () => {
    mount();
    expect(document.querySelector('[data-keyboard-catch]')).toBeNull();
  });

  it('puts an invisible editable catch right after the editor on Android', () => {
    platform.android = true;
    const { root } = mount();
    const catcher = root.nextElementSibling as HTMLElement;
    expect(catcher.hasAttribute('data-keyboard-catch')).toBe(true);
    expect(catcher.getAttribute('contenteditable')).toBe('true');
    expect(catcher.getAttribute('aria-hidden')).toBe('true');
    expect(catcher.tabIndex).toBe(-1);
  });

  it('refuses typing in the catch and hands a focus back to the editor', () => {
    platform.android = true;
    const { editor, root } = mount();
    const catcher = root.nextElementSibling as HTMLElement;
    const typed = new InputEvent('beforeinput', { inputType: 'insertText', data: 'x', cancelable: true });
    catcher.dispatchEvent(typed);
    expect(typed.defaultPrevented).toBe(true);
    const focus = vi.spyOn(ReactEditor, 'focus');
    act(() => catcher.focus());
    expect(focus).toHaveBeenCalledWith(editor);
  });

  it('marks the editor while its page text is not empty, so the placeholder hides under a word being composed', () => {
    const { root } = mount();
    expect(root.hasAttribute('data-has-text')).toBe(false);
    const mark = root.querySelector('[data-slate-zero-width]')?.firstChild;
    if (!mark) throw new Error('no zero-width mark');
    act(() => {
      mark.textContent = '\uFEFFalph';
      root.dispatchEvent(new Event('compositionupdate'));
    });
    expect(root.hasAttribute('data-has-text')).toBe(true);
    act(() => {
      mark.textContent = '\uFEFF';
      root.dispatchEvent(new Event('input'));
    });
    expect(root.hasAttribute('data-has-text')).toBe(false);
  });
});

