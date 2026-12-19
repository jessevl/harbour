/**
 * @file TitleField.tsx
 * @description The big title of a side panel: an editable heading that wraps at words and grows to the lines it needs, so "Planning with Mila and Koos" is never cut at the panel's edge the way a one-line input cuts it. It is a text area that behaves as a single line: Enter does not break the line but submits (the form around it, or `onEnter`), and a pasted line break becomes a space.
 * Used by: the event panel and the new event panel.
 */
import { useLayoutEffect, useRef, type ClipboardEvent, type KeyboardEvent } from 'react';

interface Props {
  value: string;
  onChange: (value: string) => void;
  onBlur?: () => void;
  /** Enter: defaults to submitting the form around the field. */
  onEnter?: () => void;
  placeholder?: string;
  autoFocus?: boolean;
}

export function TitleField({ value, onChange, onBlur, onEnter, placeholder, autoFocus }: Props) {
  const box = useRef<HTMLTextAreaElement>(null);
  // Fit the height to the text: the lines the width leaves, no scrollbar.
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return;
    el.style.height = 'auto';
    el.style.height = `${el.scrollHeight}px`;
  }, [value]);
  const onKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key !== 'Enter' || event.shiftKey || event.metaKey || event.ctrlKey || event.nativeEvent.isComposing) return;
    event.preventDefault();
    if (onEnter) onEnter();
    else event.currentTarget.form?.requestSubmit();
  };
  const onPaste = (event: ClipboardEvent<HTMLTextAreaElement>) => {
    const text = event.clipboardData.getData('text');
    if (!/[\r\n]/.test(text)) return;
    event.preventDefault();
    const el = event.currentTarget;
    const flat = text.replace(/\s*[\r\n]+\s*/g, ' ');
    onChange(value.slice(0, el.selectionStart) + flat + value.slice(el.selectionEnd));
  };
  return (
    <textarea
      ref={box}
      rows={1}
      value={value}
      onChange={(event) => onChange(event.target.value.replace(/[\r\n]+/g, ' '))}
      onBlur={onBlur}
      onKeyDown={onKeyDown}
      onPaste={onPaste}
      autoFocus={autoFocus}
      aria-label="Title"
      placeholder={placeholder}
      spellCheck
      className="block w-full resize-none overflow-hidden bg-transparent text-2xl font-bold leading-[1.2] tracking-[-0.02em] text-[var(--ink)] outline-none [overflow-wrap:break-word] placeholder:text-[var(--ink-2)] focus-visible:underline"
    />
  );
}
