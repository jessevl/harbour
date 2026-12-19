/**
 * @file RefusedNote.tsx
 * @description The sentence under a field the server refused (ui/useRefusedField), for a field that is not Frameer's `Input` or `Textarea` (those have their own `error`): a file picker, a list, a group of checkboxes, a textarea of Harbour's own.
 * Used by: the forms of Settings, onboarding and Contacts that mark such a field.
 */

/** The sentence under a field that is not Frameer's `Input` (which has its own `error`), in the same place and colour; `live` when the field keeps no focus to be read with. */
export function RefusedNote({ text, live = false }: { text: string | undefined; live?: boolean }) {
  if (!text) return null;
  return (
    <p role={live ? 'alert' : undefined} className="mt-1.5 text-sm font-medium text-[var(--color-state-error)]">
      {text}
    </p>
  );
}
