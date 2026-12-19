/**
 * @file SecondZonePicker.tsx
 * @description The small popover for the second time zone of the hours: a searchable zone and, when one is set, Remove. It hangs on the label in the grid's gutter when that opened it, else on the View button; a press elsewhere or Escape closes it. The choice is kept on this device (calendarPrefsStore).
 * Used by: the View menu (CalendarBarTools).
 */
import { useEffect, useMemo } from 'react';
import { autoUpdate, flip, FloatingPortal, offset, shift, useFloating } from '@floating-ui/react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { useCalendarPrefs } from '@/stores/calendarPrefsStore';
import { ZoneField } from '@/ui/ZoneField';

export function SecondZonePicker() {
  const from = useCalendarPrefs((s) => s.zonePicker);
  const zone = useCalendarPrefs((s) => s.secondZone);
  const setZone = useCalendarPrefs((s) => s.setSecondZone);
  const close = () => useCalendarPrefs.getState().setZonePicker(null);
  const reference = useMemo(() => {
    const anchor = () => (from === 'gutter' ? document.querySelector<HTMLElement>('[data-testid="second-zone-name"]') : null) ?? document.querySelector<HTMLElement>('[aria-haspopup="menu"][title="View"]');
    return { getBoundingClientRect: () => anchor()?.getBoundingClientRect() ?? new DOMRect(), get contextElement() { return anchor() ?? undefined; } };
  }, [from]);
  const {
    refs: { setFloating, setPositionReference, floating },
    floatingStyles,
  } = useFloating({ placement: 'bottom-start', strategy: 'fixed', middleware: [offset(8), flip(), shift({ padding: 8 })], whileElementsMounted: autoUpdate });
  useEffect(() => setPositionReference(reference), [reference, setPositionReference]);
  useEffect(() => {
    if (!from) return;
    const onDown = (event: PointerEvent) => {
      if (!(event.target instanceof Node && floating.current?.contains(event.target))) close();
    };
    document.addEventListener('pointerdown', onDown);
    return () => document.removeEventListener('pointerdown', onDown);
  }, [from, floating]);
  // The city field takes the focus as the popover opens, so typing a name goes into it and not to the calendar's keys.
  useEffect(() => {
    if (!from) return;
    const timer = setTimeout(() => floating.current?.querySelector('input')?.focus(), 30);
    return () => clearTimeout(timer);
  }, [from, floating]);
  if (!from) return null;
  return (
    <FloatingPortal>
      <div
        ref={setFloating}
        style={floatingStyles}
        role="dialog"
        aria-label="Hours in another zone"
        data-testid="zone-picker"
        onKeyDown={(event) => {
          // Letters typed here are for the field: none reaches the calendar's one-key shortcuts.
          event.nativeEvent.stopPropagation();
          if (event.key === 'Escape') {
            event.stopPropagation();
            close();
          }
        }}
        className="z-40 flex w-64 flex-col gap-2 rounded-[16px] border border-[var(--line)] bg-[var(--paper)] p-3 shadow-[var(--shadow-float)]"
      >
        <div className="flex items-center gap-2 text-[13px] font-semibold text-[var(--ink)]">
          <LineIcon name="globe" size={18} className="flex-shrink-0 text-[var(--ink-2)]" />
          Second time zone
        </div>
        <ZoneField
          label="Second time zone"
          value={zone}
          onPick={(next) => {
            setZone(next);
            close();
          }}
          clearable
          className="w-full"
        />
        {zone ? (
          <button
            type="button"
            onClick={() => {
              setZone('');
              close();
            }}
            className="h-8 self-start rounded-full px-3 text-[13px] font-medium text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
          >
            Remove
          </button>
        ) : null}
      </div>
    </FloatingPortal>
  );
}
