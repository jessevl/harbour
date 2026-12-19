/**
 * @file TravelLeadIn.tsx
 * @description The hatched strip before an event that has travel time, in the event's colour, as tall as the travel and as wide as the block it leads into; it takes no clicks and the screen reader reads it with the block's own name ("Travel 30 min"). A lead-in that would start before midnight is cut at the top of the day.
 * Used by: the time grid (day and week).
 */
import type { Instance } from '@/api/davTypes';
import { minutesOf } from '@/lib/calendarDates';
import { hueVar } from '@/lib/hue';
import { leadIn, leadOver, travelLabel } from '@/lib/travel';
import { columnBox, hourPx, type Placed } from './layout';

export function TravelLeadIn({ placed, open = false }: { placed: Placed; open?: boolean }) {
  const { instance, column, columns } = placed;
  const span = instance.allDay ? null : leadIn(minutesOf(instance.start), instance.travel ?? 0);
  if (!span) return null;
  const hue = open ? 'gray' : instance.hue;
  return (
    <div
      data-testid="travel-lead-in"
      data-for={instance.key}
      role="img"
      aria-label={`Travel ${travelLabel(instance.travel ?? 0)} before ${instance.summary}`}
      className="pointer-events-none absolute rounded-t-[10px]"
      style={{
        top: (span[0] / 60) * hourPx() + 1,
        height: ((span[1] - span[0]) / 60) * hourPx(),
        ...columnBox(column, columns, 0, placed.indent),
        background: `repeating-linear-gradient(135deg, ${hueVar(hue, 'fill')} 0 4px, transparent 4px 9px)`,
        boxShadow: `inset 0 0 0 1px ${hueVar(hue, 'fill')}`,
      }}
    />
  );
}

/** The part of an event's travel that falls on the evening before it, drawn at the foot of the previous day's column across its width. */
export function TravelLeadOver({ instance, open = false }: { instance: Instance; open?: boolean }) {
  const span = leadOver(minutesOf(instance.start), instance.travel ?? 0);
  if (!span) return null;
  const hue = open ? 'gray' : instance.hue;
  return (
    <div
      data-testid="travel-lead-over"
      data-for={instance.key}
      role="img"
      aria-label={`Travel ${travelLabel(instance.travel ?? 0)} before ${instance.summary}, the next day`}
      className="pointer-events-none absolute left-1 right-1"
      style={{
        top: (span[0] / 60) * hourPx(),
        height: ((span[1] - span[0]) / 60) * hourPx() - 1,
        background: `repeating-linear-gradient(135deg, ${hueVar(hue, 'fill')} 0 4px, transparent 4px 9px)`,
        boxShadow: `inset 0 0 0 1px ${hueVar(hue, 'fill')}`,
      }}
    />
  );
}
