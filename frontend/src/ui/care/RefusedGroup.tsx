/**
 * @file RefusedGroup.tsx
 * @description The mark of a refused field for a Care form's field that is a group of controls (avatar toggles, a date range, a list of days) rather than one input: a labelled group that takes the focus when the server refused one of its fields (`ui/useRefusedField`), is described by the form's sentence for it, and says that sentence under the controls. Without a refusal it is a plain group.
 * Used by: the Care forms (Ask, Away, Swap, Sick, Add care, Remove care, Place).
 */
import type { ReactNode } from 'react';
import type { RefusedField } from '@/ui/useRefusedField';
import { RefusedNote } from '@/ui/RefusedNote';

interface Props {
  refused: RefusedField;
  /** The server's field names this group holds. */
  names: string[];
  label: string;
  className?: string;
  children: ReactNode;
}

export function RefusedGroup({ refused, names, label, className, children }: Props) {
  const mark = refused.mark(...names);
  const marked = mark['data-refused'] !== undefined;
  return (
    <div>
      <div role="group" aria-label={label} aria-description={mark['aria-description']} data-refused={mark['data-refused']} tabIndex={marked ? -1 : undefined} onInput={mark.onInput} onClick={marked ? mark.onInput : undefined} className={`${className ?? ''} outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]`}>
        {children}
      </div>
      <RefusedNote text={refused.said(...names)} />
    </div>
  );
}
