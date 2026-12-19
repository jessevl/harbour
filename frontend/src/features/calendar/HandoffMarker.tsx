/**
 * @file HandoffMarker.tsx
 * @description A care handoff (a drop-off or pick-up) as a bar across the whole width of its day column, at its time and as tall as it lasts (at least one line), over the events it meets: in the colour of who does it, or hatched in the child's colour while nobody does it yet (side-by-side colours for several), with one line of text ("Drop off Nina · Jelle", "Pick up Tim · Who?") and the whole text with its times in its tooltip and label. It is pressed, or reached with Tab, to open: one handoff opens its panel, several that share a slot open a small list, each a button that opens that handoff's panel. On a touch screen the hit area grows to 44 px so a finger finds it.
 * Used by: the time grid (day and week).
 */
import { useState, type CSSProperties } from 'react';
import { useContextMenu, type ContextMenuItem } from '@frameer/components';
import { autoUpdate, flip, FloatingPortal, offset, shift, useClick, useDismiss, useFloating, useInteractions, useRole } from '@floating-ui/react';
import { timeSpan } from '@/lib/calendarDates';
import type { Person } from '@/api/types';
import type { Marker } from '@/lib/handoffGroups';
import { hueVar } from '@/lib/hue';
import { barBox } from './handoffBars';
import { WHO } from './looks';
import type { BlockEdit } from './useBlockEdit';

interface Props {
  marker: Marker;
  onOpen: (key: string) => void;
  /** Moving a single handoff in time (drag, or the arrow keys when it has the focus); its length is set in its panel. */
  edit?: BlockEdit | undefined;
  selected?: boolean;
  /** The right-click menu of a single handoff (Who does it, Open the care day, ...); a group of several has none. */
  menu?: (() => ContextMenuItem[]) | undefined;
}

const HATCH = 'repeating-linear-gradient(135deg, transparent 0 4px, var(--paper) 4px 6px)';

/** The bar's colour: one fill, or the fills side by side for several people (gray without anyone), hatched while nobody does it. */
function paint(people: readonly Person[], open: boolean): CSSProperties {
  const step = 100 / Math.max(people.length, 1);
  const side = people.length > 1 ? [`linear-gradient(to right, ${people.map((p, i) => `${hueVar(p.hue, 'fill')} ${i * step}% ${(i + 1) * step}%`).join(', ')})`] : [];
  const layers = [...(open ? [HATCH] : []), ...side];
  return { backgroundColor: hueVar(people[0]?.hue ?? 'gray', 'fill'), ...(layers.length > 0 ? { backgroundImage: layers.join(', ') } : {}) };
}

/** The words on the bar: a handoff and who does it ("Who?" while nobody does), or a group and its children. */
function barWords(marker: Marker): string {
  if (marker.members.length > 1) return marker.names.length > 0 ? `${marker.label} · ${marker.names.join(', ')}` : marker.label;
  if (marker.open) return `${marker.label} · ${WHO}`;
  return marker.doers.length > 0 ? `${marker.label} · ${marker.doers.map((p) => p.name).join(', ')}` : marker.label;
}

export function HandoffMarker({ marker, onOpen, edit, selected = false, menu }: Props) {
  const [open, setOpen] = useState(false);
  const { refs: { setReference, setFloating }, floatingStyles, context } = useFloating({ open, onOpenChange: setOpen, placement: 'bottom-start', middleware: [offset(4), flip(), shift({ padding: 8 })], whileElementsMounted: autoUpdate });
  const several = marker.members.length > 1;
  const menuCtx = useContextMenu(() => (several ? [] : (menu?.() ?? [])), { label: `Actions for ${marker.members[0]?.summary ?? marker.label}` });
  const { getReferenceProps, getFloatingProps } = useInteractions([useClick(context, { enabled: several }), useDismiss(context), useRole(context, { role: 'dialog' })]);
  const first = marker.members[0];
  const when = timeSpan(marker.members.reduce((a, m) => (m.start < a ? m.start : a), first?.start ?? ''), marker.members.reduce((a, m) => (m.end > a ? m.end : a), first?.end ?? ''));
  const text = barWords(marker);
  const box = barBox(marker);
  const ink = hueVar(marker.paint[0]?.hue ?? 'gray', 'ink');
  return (
    <>
      <button
        ref={setReference}
        type="button"
        data-testid={several ? 'handoff-group' : 'handoff-marker'}
        data-key={marker.key}
        data-open={marker.open ? '' : undefined}
        title={`${text}, ${when}${marker.open ? ', nobody yet' : ''}`}
        aria-label={`${text}, ${when}${marker.open ? ', nobody yet' : ''}. ${several ? 'Open the list' : 'Open'}`}
        aria-haspopup={several ? 'dialog' : undefined}
        aria-expanded={several ? open : undefined}
        data-selected={selected ? '' : undefined}
        data-editable={edit ? '' : undefined}
        draggable={edit !== undefined && !edit.resizing}
        onDragStart={edit?.onDragStart}
        onDragEnd={edit?.onDragEnd}
        onBlur={edit?.onBlur}
        onKeyDown={(event) => edit?.onKeyDown(event)}
        {...(several || !menu ? {} : menuCtx.triggerProps)}
        {...getReferenceProps({ onClick: several ? undefined : () => first && onOpen(first.key) })}
        className={`absolute left-[3px] right-[3px] z-20 flex cursor-pointer items-center rounded-md px-1.5 text-left outline-none before:absolute before:inset-x-0 before:-inset-y-px before:content-[''] focus-visible:shadow-[0_0_0_2px_var(--coral)] pointer-coarse:before:-inset-y-[13px] ${selected ? 'shadow-[0_0_0_2px_var(--coral)]' : 'shadow-[0_0_0_1px_var(--paper)]'}`}
        style={{ top: box.top, height: box.height, color: ink, ...paint(marker.paint, marker.open) }}
      >
        <span aria-hidden="true" className="min-w-0 truncate text-[11px] font-semibold leading-[14px]">
          {text}
        </span>
      </button>
      {several ? null : menuCtx.menu}
      {open ? (
        <FloatingPortal>
          <div ref={setFloating} style={floatingStyles} {...getFloatingProps()} aria-label={marker.label} className="z-40 flex min-w-[220px] flex-col gap-0.5 rounded-[16px] border border-[var(--line)] bg-[var(--paper)] p-1.5 shadow-[var(--shadow-float)]">
            {marker.members.map((member) => (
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
