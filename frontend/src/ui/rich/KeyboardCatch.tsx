/**
 * @file KeyboardCatch.tsx
 * @description Two fixes for typing into a Slate editor with a phone's on-screen keyboard, rendered right after the `<Editable>`.
 * The catch (Android only): when a Backspace removes a line break, Chrome on Android moves the caret for a moment to the first text after the editor, while the editor keeps the focus, and Slate puts it back a few milliseconds later. If that text is not editable (a toolbar, a button, any words), Chrome has already told Android there is no text field, and Android closes the keyboard; the next letters are lost. Newer Slate releases do the same (tried up to slate-react 0.147.11). An editable element right after the editor gives the caret somewhere editable to land, so the keyboard stays: one pixel high, invisible, hidden from assistive technology and out of the Tab order. It takes no typing, and a focus that lands in it goes back to the editor.
 * The placeholder (all platforms): Slate shows the placeholder while its own text is empty, and on Android a word being composed is not in Slate's text until it is committed, so the placeholder showed under the word. `data-has-text` on the editor says that its page text is not empty; index.css hides the placeholder then.
 * Used by: ComposeEditor (a mail, a saved reply) and SignatureEditor.
 */
import { useEffect, useRef } from 'react';
import { IS_ANDROID } from 'slate-dom';
import { ReactEditor, useSlateStatic } from 'slate-react';

/** Whether the editor's page text has anything in it apart from its placeholder and Slate's zero-width marks. */
function hasPageText(root: HTMLElement): boolean {
  const placeholder = root.querySelector('[data-slate-placeholder]')?.textContent ?? '';
  const text = (root.textContent ?? '').replace(placeholder, '').replace(/\uFEFF/g, '');
  return text.trim().length > 0;
}

export function KeyboardCatch() {
  const editor = useSlateStatic();
  const catcher = useRef<HTMLDivElement>(null);

  useEffect(() => {
    let root: HTMLElement;
    try {
      root = ReactEditor.toDOMNode(editor, editor);
    } catch {
      return; // The editor is not on the page (yet): there is nothing to mark.
    }
    const mark = () => root.toggleAttribute('data-has-text', hasPageText(root));
    mark();
    for (const type of ['input', 'compositionupdate', 'compositionend']) root.addEventListener(type, mark);
    return () => {
      for (const type of ['input', 'compositionupdate', 'compositionend']) root.removeEventListener(type, mark);
    };
  }, [editor]);

  useEffect(() => {
    const node = catcher.current;
    if (!node) return;
    // Typing that lands here in the moment the caret is in it would be lost from sight: it is refused.
    const refuse = (event: Event) => event.preventDefault();
    node.addEventListener('beforeinput', refuse);
    return () => node.removeEventListener('beforeinput', refuse);
  }, []);

  if (!IS_ANDROID) return null;
  return (
    <div
      ref={catcher}
      contentEditable
      suppressContentEditableWarning
      tabIndex={-1}
      aria-hidden="true"
      data-keyboard-catch=""
      onFocus={() => ReactEditor.focus(editor)}
      className="pointer-events-none h-px overflow-hidden opacity-0 outline-none"
    >
      {'\u200b'}
    </div>
  );
}
