/**
 * @file useCareBands.ts
 * @description The care week in the calendar: starts the care store for the shown week and turns its days into the Care row's lines (CareRow): per visible child and day the place per half day with who drops off and who picks up. In Week and Day the row sits under the all-day row, in Lanes each child's lane has the same line in its cell. The away line ("Oma and Opa away" for helpers, "Jelle away" for adults, on any day of the week) stays a context band in the all-day row and the Everyone lane. Lines follow the child's People toggle; there is no Care toggle. A line opens its care day in the side panel (`onOpenBlock`); the drop-off and pick-up events show at their own times. When the calendar's window changes (a pick-up moved or given to someone else), the care week is asked again, since that is the day's handoff now.
 * Used by: the calendar page.
 */
import { useEffect, useMemo } from 'react';
import { useNavigate } from '@tanstack/react-router';
import type { BandItem } from '@/ui/ContextBand';
import type { CareDay } from '@/api/careTypes';
import { awayLines } from '@/lib/careBands';
import { careRowLine } from '@/lib/careRow';
import { weekStart } from '@/lib/calendarDates';
import { useCalendarStore } from '@/stores/calendarStore';
import { useCareIntentStore } from '@/stores/careIntentStore';
import { useCareStore } from '@/stores/careStore';
import type { CareLineItem } from '@/ui/CareRow';
import { careItemMenu } from '@/ui/care/careItemMenu';
import { peopleById } from '@/ui/care/careWords';
import type { CalendarData } from './useCalendarData';

export interface CareBands {
  /** The Everyone lane's away line on a day (a lane with no care of its own has none). */
  bandsFor: (lane: string, day: string) => readonly BandItem[];
  /** The all-day row's away lines per day (helpers and adults). */
  allDay: ReadonlyMap<string, readonly BandItem[]>;
  /** The Care row's lines per day, one per visible child. */
  lines: ReadonlyMap<string, readonly CareLineItem[]>;
  /** The children whose People toggle is on, in the household's order: the Care rows. */
  kids: readonly string[];
  /** A child's line in their lane on a day. */
  lineFor: (lane: string, day: string) => CareLineItem | null;
}

const NO_BANDS: readonly BandItem[] = [];
const NO_LINES: ReadonlyMap<string, readonly CareLineItem[]> = new Map();
const NO_KIDS: readonly string[] = [];

export function useCareBands(data: CalendarData, enabled: boolean, onOpenBlock: (block: string) => void): CareBands {
  // Care weeks are asked for and kept by the household's first day of the week, as the server answers them.
  const first = useCalendarStore((s) => s.firstDay);
  const monday = data.days[0] ? weekStart(data.days[0], first) : '';
  const weeks = useCareStore((s) => s.weeks);
  const places = useCareStore((s) => s.places);
  const axis = useCareStore((s) => s.axis);
  const forbidden = useCareStore((s) => s.forbidden);
  const version = useCalendarStore((s) => s.answer?.version ?? '');
  const hidden = useCalendarStore((s) => s.toggles.hiddenPeople);
  const navigate = useNavigate();

  useEffect(() => {
    if (!enabled || monday === '') return;
    return useCareStore.getState().start(monday);
  }, [enabled, monday]);
  useEffect(() => {
    if (enabled && version !== '') useCareStore.getState().refresh();
  }, [enabled, version]);
  // A view of more than one week (the Agenda) has the others' care asked for too; the first week is the store's own.
  const others = [...new Set(data.days.map((day) => weekStart(day, first)))].filter((m) => m !== monday).join(',');
  useEffect(() => {
    if (enabled && others !== '') useCareStore.getState().loadWeeks(others.split(','));
  }, [enabled, others, version]);

  return useMemo(() => {
    const byDay = new Map<string, CareDay>();
    if (enabled && !forbidden) {
      for (const day of data.days) {
        const found = weeks[weekStart(day, first)]?.days.find((d) => d.date === day);
        if (found) byDay.set(day, found);
      }
    }
    const people = peopleById(data.people);
    const adult = data.people.find((p) => p.id === data.me)?.role === 'adult';
    const children = data.people.filter((p) => p.role === 'kid' && !hidden.includes(p.id));
    const placeNames = new Map(places.map((p) => [p.id, p.name]));
    // The adults away on a date come from its week's away days, which hold every day of the seven (care days or not).
    const adultsAway = (date: string): readonly string[] => (enabled && !forbidden ? (weeks[weekStart(date, first)]?.away?.find((a) => a.date === date)?.people ?? []) : []);
    const away = (date: string): BandItem[] => awayLines(byDay.get(date), people, adultsAway(date)).map((label, i) => ({ key: `care-away-${date}-${i}`, label }));
    // Ill and Swap open the care day, whose panel holds their dialogs; Remove goes to the plan, whose list holds its own (careIntentStore).
    const menuOf = (day: CareDay, block: string) => {
      const ask = useCareIntentStore.getState().ask;
      const rule = day.blocks.find((b) => b.key === block)?.rule;
      const viaDay = (kind: 'sick' | 'swap') => () => {
        onOpenBlock(block);
        ask({ kind, block });
      };
      return careItemMenu({
        adult,
        openDay: () => onOpenBlock(block),
        changeUsualWeek: () => void navigate({ to: '/settings/$section', params: { section: 'care-plan' } }),
        sick: viaDay('sick'),
        swap: viaDay('swap'),
        remove: rule
          ? () => {
              ask({ kind: 'remove', rule });
              void navigate({ to: '/settings/$section', params: { section: 'care-plan' } });
            }
          : undefined,
      });
    };
    const lineOf =(day: CareDay, child: string): CareLineItem | null => {
      const line = careRowLine(day, child, people, axis, placeNames);
      return line ? { ...line, onOpen: () => onOpenBlock(line.block), menu: (item) => menuOf(day, item.block) } : null;
    };
    const allDay = new Map<string, BandItem[]>();
    const lines = new Map<string, CareLineItem[]>();
    for (const date of data.days) {
      const here = away(date);
      if (here.length > 0) allDay.set(date, here);
    }
    for (const [date, day] of byDay) {
      lines.set(date, children.flatMap((c) => lineOf(day, c.id) ?? []));
    }
    const bandsFor = (lane: string, date: string): readonly BandItem[] => (lane === 'everyone' ? (allDay.get(date) ?? NO_BANDS) : NO_BANDS);
    const lineFor = (lane: string, date: string): CareLineItem | null => {
      const day = byDay.get(date);
      return day && children.some((c) => c.id === lane) ? lineOf(day, lane) : null;
    };
    return { bandsFor, allDay, lines: enabled ? lines : NO_LINES, kids: enabled ? children.map((c) => c.id) : NO_KIDS, lineFor };
  }, [enabled, forbidden, first, weeks, places, axis, data.days, data.people, data.me, hidden, onOpenBlock, navigate]);
}
