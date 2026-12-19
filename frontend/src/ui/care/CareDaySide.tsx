/**
 * @file CareDaySide.tsx
 * @description The care day in the calendar's side panel: a press on a care band opens it. It is the day panel of the block (drop-off and pick-up with their people, the group, Swap this day and Call in sick for adults) with links to the day's drop-off and pick-up events, which are ordinary events, and "Change the usual week", which opens Settings › Care plan. It selects the block in the care store, so the day's details load. Swap this day and Call in sick are forms of the calendar's panel: this part hands them to the page (`onForm`), which shows them as a sub-view with Back, since the block is gone once the child is called in sick.
 * Used by: the calendar page.
 */
import { useEffect, useMemo } from 'react';
import { AppLink } from '@frameer/shell/AppLink';
import type { Person } from '@/api/types';
import { useCareIntentStore } from '@/stores/careIntentStore';
import { useCareStore } from '@/stores/careStore';
import { CareDayPanel } from './CareDayPanel';
import { peopleById } from './careWords';
import type { CareForm } from '@/stores/careFormStore';

export interface HandoffLink {
  key: string;
  label: string;
}

interface Props {
  /** The block's key (`<date>/<child>/<HHMM>`). */
  block: string;
  people: readonly Person[];
  canEdit: boolean;
  /** The day's drop-off and pick-up events of the block's child. */
  events: readonly HandoffLink[];
  onOpenEvent: (key: string) => void;
  /** Opens Swap this day or Call in sick in the page's panel. */
  onForm: (form: Extract<CareForm, { kind: 'swap' | 'sick' }>) => void;
}

const LINK = 'rounded-md text-left text-[13px] text-[var(--coral-ink)] underline outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

export function CareDaySide({ block: key, people, canEdit, events, onOpenEvent, onForm }: Props) {
  const { weeks, day, dayFailed, axis, places } = useCareStore();
  const index = useMemo(() => peopleById(people), [people]);
  const date = key.slice(0, 10);
  useEffect(() => {
    useCareStore.getState().select(key);
  }, [key]);

  // The care item's menu asked for the sick form on this block (careIntentStore): open it once and clear the ask.
  const askedSick = useCareIntentStore((s) => s.intent?.kind === 'sick' && s.intent.block === key);
  useEffect(() => {
    if (!askedSick) return;
    onForm({ kind: 'sick', child: key.split('/')[1] ?? '', date, people, placeNames: new Map(places.map((p) => [p.id, p.name])) });
    useCareIntentStore.getState().clear();
  }, [askedSick]); // eslint-disable-line react-hooks/exhaustive-deps -- once per ask

  const week = Object.values(weeks).find((w) => w.days.some((d) => d.date === date));
  const block = week?.days.find((d) => d.date === date)?.blocks.find((b) => b.key === key);
  const child = block ? week?.children.find((c) => c.id === block.child) : undefined;
  if (!week || !block || !child) {
    return (
      <p role="status" className="px-5 py-4 text-[13px] text-[var(--ink-2)]">
        This care is no longer on the day.
      </p>
    );
  }
  const placeNames = new Map(places.map((p) => [p.id, p.name]));
  const placeName = block.place ? (places.find((p) => p.id === block.place)?.name ?? '') : '';
  return (
    <>
      <CareDayPanel block={block} child={child.name} placeName={placeName} day={day?.date === date ? day : null} failed={dayFailed} onRetry={() => useCareStore.getState().retryDay()} days={week.days.map((d) => d.date)} people={people} peopleById={index} axis={axis} canEdit={canEdit} onSick={() => onForm({ kind: 'sick', child: block.child, date, people, placeNames })} onSwap={() => onForm({ kind: 'swap', block, childName: child.name, date, days: week.days.map((d) => d.date), people })}>
        <div className="flex flex-col gap-1.5 border-t border-[var(--line)] pt-2.5" data-testid="care-panel-links">
          <div className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">In the calendar</div>
          {events.map((event) => (
            <button key={event.key} type="button" onClick={() => onOpenEvent(event.key)} className={LINK}>
              {event.label}
            </button>
          ))}
          {canEdit ? (
            <AppLink href="/settings/care-plan" className={LINK}>
              Change the usual week
            </AppLink>
          ) : null}
        </div>
      </CareDayPanel>
    </>
  );
}
