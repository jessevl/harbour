/**
 * @file paste.ts
 * @description Copy and paste of events (beside Duplicate): Copy keeps the event, Paste makes a new event from it at the chosen slot or day, with the same fields Duplicate keeps (same length, place, people and repeat dropped for the pasted one; no guests, no mail it came from). Where it lands: a slot pulled out in the hours wins (its day and start), else the day of the selected event or the last empty column pressed (the copied event's own time of day), else the day the view is on. The copy is made on the server (it needs the stored text), moved to the target with one patch, and offered with an Undo toast that deletes it without keeping it in Recently deleted. The reasons something cannot be copied or pasted are said in words, never by doing nothing.
 * Used by: the calendar page (the Ctrl/Cmd+C and Ctrl/Cmd+V shortcuts) and the event menu.
 */
import { calendarName } from '@/lib/calendarDefault';
import { toastError, toastInfo, toastSuccess } from '@frameer/components';
import { duplicateObject, responseStatus } from '@/api/calendarApi';
import type { CalCollection, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { daysBetween, minutesOf } from '@/lib/calendarDates';
import { useCalendarStore } from '@/stores/calendarStore';
import { useEventClipboard } from '@/stores/eventClipboardStore';
import { useNavigationStore } from '@/stores/navigationStore';
import { queueDelete, queuePatch } from '@/sync/dav/operations';
import { refetchOpenWindows } from '@/sync/dav/windows';
import { editContext, fieldsOf, patchOf, type EditFields } from './eventEdit';
import { clampStart, daySpan, movedFields, shiftedFields, snapMinutes } from './moveMath';

/** Where the pasted event goes: a day, and the minutes after midnight it starts at (null for an all-day event). */
export interface PasteTarget {
  day: string;
  start: number | null;
}

export interface PasteWhere {
  /** The slot pulled out in the hours, if one is held. */
  slot: { day: string; from: number } | null;
  /** The day of the selected event. */
  selectedDay: string | null;
  /** The day of the last empty column pressed. */
  focusDay: string | null;
  /** The minute the last empty press snapped to on that day; a paste starts there. */
  focusFrom?: number | null;
  /** The days the view shows, and the day it is on. */
  days: readonly string[];
  anchor: string;
}

/** Where a pasted copy of `clip` lands. The slot's start is kept inside its day for the event's length. */
export function pasteTarget(clip: Pick<Instance, 'start' | 'end' | 'allDay'>, where: PasteWhere): PasteTarget {
  const shown = (day: string | null) => (day !== null && where.days.includes(day) ? day : null);
  const day = shown(where.slot?.day ?? null) ?? shown(where.selectedDay) ?? shown(where.focusDay) ?? shown(where.anchor) ?? where.days[0] ?? where.anchor;
  if (clip.allDay) return { day, start: null };
  const span = daySpan(clip);
  const length = span ? span.to - span.from : 60;
  if (where.slot && where.slot.day === day) return { day, start: clampStart(snapMinutes(where.slot.from), length) };
  if (where.focusFrom != null && day === where.focusDay && where.selectedDay === null) return { day, start: clampStart(snapMinutes(where.focusFrom), length) };
  return { day, start: minutesOf(clip.start) };
}

/** The fields of the copy as pasted: moved to the target keeping its length, and not repeating (a pasted occurrence is one event). */
export function pastedFields(copy: EditFields, clip: Pick<Instance, 'start' | 'end' | 'allDay'>, target: PasteTarget): EditFields {
  const span = daySpan(clip);
  const moved = span && target.start !== null ? movedFields(copy, span, target.day, target.start) : shiftedFields(copy, daysBetween(copy.day, target.day));
  return { ...moved, rrule: '' };
}

/** Why `instance` cannot be copied, or null when it can. */
export function whyNoCopy(instance: Instance): string | null {
  if (instance.plan != null) return 'A drop-off or pick-up comes from the care plan, so it cannot be copied. Change it in the care plan.';
  if (instance.readOnly) return 'This event comes from a calendar you cannot copy from.';
  return null;
}

/** Why this person cannot paste an event, or null when they can: only adults and kids have a calendar to paste into. */
export function whyNoPaste(role: Person['role'] | undefined): string | null {
  return role === 'adult' || role === 'kid' ? null : 'Only adults and kids have a calendar to paste into, so nothing was pasted.';
}

/** Copies `instance` (or says why not). */
export function copyEvent(instance: Instance): boolean {
  const why = whyNoCopy(instance);
  if (why) {
    toastInfo(why);
    return false;
  }
  useEventClipboard.getState().copy(instance);
  toastInfo(`Copied ${instance.summary}. Paste it with ${/Mac|iPhone|iPad/.test(navigator.platform) ? 'Cmd' : 'Ctrl'}+V.`);
  return true;
}

/** The toast after a paste. A copy of an event that repeats says it is this one event, once, so nobody expects the whole series to have come along. */
export function pasteMessage(summary: string, calendar: string | undefined, repeats: boolean): string {
  const where = calendar ? ` in ${calendar}` : '';
  return repeats ? `Pasted this one ${summary}${where}. It does not repeat.` : `Pasted ${summary}${where}`;
}

/** Pastes the copied event at `target`; the answer is false when nothing was pasted. */
export async function pasteEvent(role: Person['role'] | undefined, collections: readonly CalCollection[], where: PasteWhere): Promise<boolean> {
  const clip = useEventClipboard.getState().copied;
  if (!clip) {
    toastInfo('Nothing to paste yet. Select an event and copy it first.');
    return false;
  }
  const why = whyNoPaste(role);
  if (why) {
    toastInfo(why);
    return false;
  }
  const target = pasteTarget(clip, where);
  const store = useCalendarStore.getState();
  try {
    const { object, instances } = await duplicateObject(clip.object);
    const copy = instances.find((i) => i.start === clip.start) ?? instances[0];
    if (copy) {
      const base = fieldsOf(copy, '', object.master.rrule ?? '');
      const { to, started } = patchOf(base, pastedFields(base, clip, target), editContext(object, store.tz, 'series'));
      if (Object.keys(to).length > 0) await queuePatch(object.id, { scope: 'series', to, started });
    }
    await refetchOpenWindows();
    const placed = copy ? (useCalendarStore.getState().answer?.instances.find((i) => i.object === object.id) ?? copy) : null;
    if (placed) {
      store.select(placed.key);
      useNavigationStore.getState().setSidePanelOpen(true);
    }
    // The copy goes to the same calendar or, when that one cannot be written, to the person's own: the toast names where it went.
    const home = collections.find((c) => c.id === object.collection);
    const name = home ? calendarName(home) : undefined;
    toastSuccess(pasteMessage(clip.summary, name, Boolean(object.master.rrule)), () => void queueDelete(object.id, { scope: 'series', silent: true, keep: false }));
    return true;
  } catch (error) {
    toastError(responseStatus(error) === 409 ? 'This event cannot be copied.' : 'Could not paste the event.');
    return false;
  }
}
