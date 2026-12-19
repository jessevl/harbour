/**
 * @file ScopePopover.tsx
 * @description The small popover that opens at a block after it was moved or resized when the event repeats (a block, or a chip in the all-day row, Month or Lanes: whatever carries its key as `data-key`): "Only this event", "This and following", "All events" (the event panel's words), and Cancel, which puts the block back. It floats beside the block at its proposed place; Escape or a press anywhere else cancels, and focus goes to the first choice.
 * Used by: the time grid, Month and Lanes.
 */
import { useEffect, useMemo, useRef } from 'react';
import { autoUpdate, flip, FloatingPortal, offset, shift, useFloating } from '@floating-ui/react';
import { EDIT_SCOPES, type EditScope } from './eventEdit';

interface Props {
  /** The key of the block the popover hangs on. */
  blockKey: string;
  onChoose: (scope: EditScope) => void;
  onCancel: () => void;
}

const BUTTON = 'h-8 rounded-full px-3 text-left text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

export function ScopePopover({ blockKey, onChoose, onCancel }: Props) {
  // Where focus was when the popover opened (a block's edge, when it was moved with the keyboard): it goes back there.
  const opener = useRef(document.activeElement);
  useEffect(
    () => () => {
      const was = opener.current;
      if (was instanceof HTMLElement && was !== document.body && was.isConnected) was.focus();
    },
    [],
  );
  // The block is the anchor; a virtual reference reads it when asked, so no state follows it.
  const reference = useMemo(() => {
    const block = () => Array.from(document.querySelectorAll<HTMLElement>('[data-key]')).find((element) => element.dataset.key === blockKey);
    return { getBoundingClientRect: () => block()?.getBoundingClientRect() ?? new DOMRect(), get contextElement() { return block(); } };
  }, [blockKey]);
  const {
    refs: { setFloating, setPositionReference, floating },
    floatingStyles,
  } = useFloating({ placement: 'right-start', strategy: 'fixed', middleware: [offset(8), flip(), shift({ padding: 8 })], whileElementsMounted: autoUpdate });
  useEffect(() => setPositionReference(reference), [reference, setPositionReference]);

  // A press anywhere else leaves the block where it was.
  useEffect(() => {
    const onDown = (event: PointerEvent) => {
      if (!(event.target instanceof Node && floating.current?.contains(event.target))) onCancel();
    };
    document.addEventListener('pointerdown', onDown);
    return () => document.removeEventListener('pointerdown', onDown);
  }, [floating, onCancel]);

  return (
    <FloatingPortal>
      <div
        ref={setFloating}
        style={floatingStyles}
        role="dialog"
        aria-label="Apply the change to"
        data-testid="scope-popover"
        onKeyDown={(event) => {
          if (event.key === 'Escape') {
            event.stopPropagation();
            onCancel();
          }
        }}
        className="z-40 flex w-[200px] flex-col gap-0.5 rounded-[16px] border border-[var(--line)] bg-[var(--paper)] p-1.5 shadow-[var(--shadow-float)]"
      >
        {EDIT_SCOPES.map((option, index) => (
          <button key={option.value} type="button" autoFocus={index === 0} onClick={() => onChoose(option.value)} className={BUTTON}>
            {option.label}
          </button>
        ))}
        <button type="button" onClick={onCancel} className={`${BUTTON} text-[var(--ink-2)]`}>
          Cancel
        </button>
      </div>
    </FloatingPortal>
  );
}
