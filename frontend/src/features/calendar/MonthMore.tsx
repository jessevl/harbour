/**
 * @file MonthMore.tsx
 * @description A month cell's popover: the "+ N more" button and the day's small care glyph (by the day number) open the same small list of the day's events, each with its time, and choosing one opens it. The list holds everything of the day in rank order, not only what did not fit.
 * Used by: the month view.
 */
import { useState, type ReactNode } from 'react';
import { autoUpdate, flip, FloatingPortal, offset, shift, useClick, useDismiss, useFloating, useInteractions, useRole } from '@floating-ui/react';
import type { Instance } from '@/api/davTypes';
import { dayLabel, timeSpan } from '@/lib/calendarDates';

interface Props {
  day: string;
  items: readonly Instance[];
  label: ReactNode;
  /** The button's name when its label is only a glyph. */
  ariaLabel?: string;
  className: string;
  onOpen: (key: string) => void;
}

export function MonthMore({ day, items, label, ariaLabel, className, onOpen }: Props) {
  const [open, setOpen] = useState(false);
  const { refs: { setReference, setFloating }, floatingStyles, context } = useFloating({ open, onOpenChange: setOpen, placement: 'bottom-start', middleware: [offset(4), flip(), shift({ padding: 8 })], whileElementsMounted: autoUpdate });
  const { getReferenceProps, getFloatingProps } = useInteractions([useClick(context), useDismiss(context), useRole(context, { role: 'dialog' })]);
  return (
    <>
      <button ref={setReference} type="button" aria-label={ariaLabel} title={ariaLabel} aria-haspopup="dialog" aria-expanded={open} {...getReferenceProps()} className={className}>
        {label}
      </button>
      {open ? (
        <FloatingPortal>
          <div ref={setFloating} style={floatingStyles} {...getFloatingProps()} aria-label={`Everything on ${dayLabel(day)}`} className="z-40 flex max-h-[60vh] min-w-[240px] max-w-[320px] flex-col gap-0.5 overflow-y-auto rounded-[16px] border border-[var(--line)] bg-[var(--paper)] p-1.5 shadow-[var(--shadow-float)]">
            {items.map((item) => (
              <button
                key={item.key}
                type="button"
                className="flex min-h-9 items-center justify-between gap-3 rounded-full px-3 text-left text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
                onClick={() => {
                  setOpen(false);
                  onOpen(item.key);
                }}
              >
                <span className="min-w-0 truncate font-medium">{item.summary}</span>
                <span className="flex-shrink-0 text-[12px] tabular-nums text-[var(--ink-2)]">{item.allDay ? 'All day' : timeSpan(item.start, item.end)}</span>
              </button>
            ))}
          </div>
        </FloatingPortal>
      ) : null}
    </>
  );
}
