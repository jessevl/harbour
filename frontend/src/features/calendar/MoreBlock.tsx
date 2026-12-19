/**
 * @file MoreBlock.tsx
 * @description The "+N" block at the end of a cascade of events that start together: the first two cascade as blocks, the rest would only hide each other's titles, so they are one small opaque block that opens a list of them, each a button that opens that event.
 * Used by: the time grid (day and week).
 */
import { useState } from 'react';
import { autoUpdate, flip, FloatingPortal, offset, shift, useClick, useDismiss, useFloating, useInteractions, useRole } from '@floating-ui/react';
import { timeSpan } from '@/lib/calendarDates';
import { MORE_PX, type Placed } from './layout';

export function MoreBlock({ placed, onOpen }: { placed: Placed; onOpen: (key: string) => void }) {
  const [open, setOpen] = useState(false);
  const { refs: { setReference, setFloating }, floatingStyles, context } = useFloating({ open, onOpenChange: setOpen, placement: 'bottom-start', middleware: [offset(4), flip(), shift({ padding: 8 })], whileElementsMounted: autoUpdate });
  const { getReferenceProps, getFloatingProps } = useInteractions([useClick(context), useDismiss(context), useRole(context, { role: 'dialog' })]);
  const members = placed.more ?? [];
  return (
    <>
      <button
        ref={setReference}
        type="button"
        data-testid="more-block"
        aria-label={`${members.length} more at ${timeSpan(members[0]?.start ?? '', members[0]?.end ?? '')}: open the list`}
        aria-haspopup="dialog"
        aria-expanded={open}
        {...getReferenceProps()}
        className="absolute flex cursor-pointer items-center justify-center overflow-hidden rounded-[10px] bg-[var(--paper-3)] text-[12.5px] font-semibold tabular-nums text-[var(--ink)] shadow-[inset_0_0_0_1px_var(--line-2),-1px_0_0_var(--paper)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral)]"
        style={{ top: placed.top + 1, height: placed.height - 3, left: `calc(100% - ${MORE_PX + 4}px)`, width: MORE_PX, zIndex: 5 }}
      >
        +{members.length}
      </button>
      {open ? (
        <FloatingPortal>
          <div ref={setFloating} style={floatingStyles} {...getFloatingProps()} aria-label="More events at the same time" className="z-40 flex min-w-[220px] flex-col gap-0.5 rounded-[16px] border border-[var(--line)] bg-[var(--paper)] p-1.5 shadow-[var(--shadow-float)]">
            {members.map((member) => (
              <button
                key={member.key}
                type="button"
                className="flex h-9 items-center justify-between gap-3 rounded-full px-3 text-left text-[13px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
                onClick={() => {
                  setOpen(false);
                  onOpen(member.key);
                }}
              >
                <span className="min-w-0 truncate font-medium">{member.summary}</span>
                <span className="flex-shrink-0 text-[12px] tabular-nums text-[var(--ink-2)]">{timeSpan(member.start, member.end)}</span>
              </button>
            ))}
          </div>
        </FloatingPortal>
      ) : null}
    </>
  );
}
