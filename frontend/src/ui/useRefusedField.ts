/**
 * @file useRefusedField.tsx
 * @description A form's hold on the field the server refused. `fail` puts a failed request in words (`api/requestError.ts`) with the form's sentence for each field it shows, keyed by the server's field name. When the refused field is one of them, that field is marked (`aria-invalid`, the sentence under it and as its description) and takes the focus, and `fail` returns null: the sentence under the field is the form's only word on it. Any other failure comes back in words for the form's usual place (a toast, the line under its button). Typing in the marked field, `clear` and the next failure take the mark away. A field that saves when it loses the focus (`focus: false`) is not given the focus back; its `RefusedNote` (ui/RefusedNote.tsx) is `live` instead, so the sentence is still heard. The fields map holds only fields the form shows; `words` has the sentences for fields the request sends that are not on this screen (a server address typed a step earlier), which are said in the form's usual place. A refused field neither names says "Check what you entered."
 * Used by: the forms of Settings, onboarding, Contacts, Care and the connect cards.
 */
import { useCallback, useEffect, useId, useState } from 'react';
import { requestFailure } from '@/api/requestError';

interface Mark {
  field: string;
  message: string;
}

/** What a field spreads onto its input (Frameer's `Input` and `Textarea` too): nothing until it is the refused one. */
export interface MarkProps {
  'aria-invalid'?: true;
  'aria-description'?: string;
  'data-refused'?: string;
  onInput?: () => void;
}

export interface RefusedField {
  /** The words for a failed request, or null when the refused field is marked and says it under itself. */
  fail: (error: unknown, fallback: string) => string | null;
  /** The props of the input for these server field names. */
  mark: (...names: string[]) => MarkProps;
  /** The sentence under the input for these names (Frameer's `error` prop, or `ui/RefusedNote`). */
  said: (...names: string[]) => string | undefined;
  clear: () => void;
}

interface Options {
  /** Give the marked field the focus (default); false for a field that saves when it loses it. */
  focus?: boolean;
  /** Sentences for fields the request sends that this form does not show. */
  words?: Readonly<Record<string, string>>;
}

export function useRefusedField(fields: Readonly<Record<string, string>>, { focus = true, words }: Options = {}): RefusedField {
  const token = useId();
  const [refused, setRefused] = useState<Mark | null>(null);

  // A fresh refusal moves the focus to the field, so a screen reader reads its label, that it is invalid and the sentence.
  useEffect(() => {
    if (!refused || !focus) return;
    const field = document.querySelector<HTMLElement>(`[data-refused="${token}"]`);
    field?.focus();
  }, [refused, token, focus]);

  const fail = useCallback(
    (error: unknown, fallback: string): string | null => {
      const failure = requestFailure(error, fallback, { fields: { ...words, ...fields } });
      const sentence = failure.field === undefined ? undefined : fields[failure.field];
      if (failure.field !== undefined && sentence !== undefined) {
        setRefused({ field: failure.field, message: sentence });
        return null;
      }
      setRefused(null);
      return failure.message;
    },
    [fields, words],
  );

  const clear = useCallback(() => setRefused(null), []);
  const hit = (names: string[]): Mark | null => (refused && names.includes(refused.field) ? refused : null);

  return {
    fail,
    clear,
    mark: (...names) => {
      const on = hit(names);
      return on ? { 'aria-invalid': true, 'aria-description': on.message, 'data-refused': token, onInput: clear } : {};
    },
    said: (...names) => hit(names)?.message,
  };
}
