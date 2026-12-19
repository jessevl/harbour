/**
 * @file useEventMenus.tsx
 * @description Gives the calendar its event menus: `menuFor(instance)` builds the list of eventMenu for one event from what the page holds (the objects for guests and repeats, the calendars and people for the colour a change of For takes meanwhile), and every action goes through the same queued writes as the panel (a change of who or the car is one patch to this occurrence, which the menu says under "This event only" on a repeating event; asking a helper to take a drop-off or pick-up says "Asked Oma, waiting for an answer" in a toast, as the panel says it in place, and a failure says what went wrong; a delete is queued at once with an Undo toast). A repeating event asks which events, an event with guests deleted whole asks whether to tell them (the server sends the cancellation), as the panel does. The delete and its question are deleteQuestion's, which the panel uses too.
 * Used by: the calendar page (desktop) and the phone's calendar.
 */
import { useCallback } from 'react';
import { toastError, toastSuccess } from '@frameer/components';
import { useNavigate } from '@tanstack/react-router';
import type { ContextMenuItem } from '@frameer/components';
import type { CalCollection, CalObject, Instance } from '@/api/davTypes';
import { askHandoff } from '@/api/helperApi';
import { requestErrorMessage } from '@/api/requestError';
import type { Person } from '@/api/types';
import { mailtoHref } from '@/lib/contactLinks';
import { dayOf } from '@/lib/calendarDates';
import { eventHue, eventLanes } from '@/lib/eventPeople';
import { useCareStore } from '@/stores/careStore';
import { queuePatch } from '@/sync/dav/operations';
import { duplicateEvent } from './duplicate';
import { copyEvent } from './paste';
import { isRepeating } from './eventEdit';
import { askDelete } from './deleteQuestion';
import { eventMenu, type EventMenuActions } from './eventMenu';

interface Inputs {
  objects: readonly CalObject[];
  collections: readonly CalCollection[];
  people: readonly Person[];
  me: string;
  /** Selects the event and shows its panel (not a toggle: "Open" always opens). */
  onOpen: (key: string) => void;
}

export interface EventMenus {
  menuFor: (instance: Instance) => ContextMenuItem[];
}

export function useEventMenus({ objects, collections, people, me, onOpen }: Inputs): EventMenus {
  const navigate = useNavigate();
  const objectOf = useCallback((instance: Instance) => objects.find((o) => o.id === instance.object), [objects]);

  const change = useCallback(
    (instance: Instance, to: Record<string, unknown>, started: Record<string, unknown>, ids?: string[]) => {
      const collection = collections.find((c) => c.id === instance.collection);
      void queuePatch(instance.object, {
        scope: 'occurrence',
        ...(instance.recurrenceId ? { recurrenceId: instance.recurrenceId } : {}),
        to,
        started,
        ...(ids && collection ? { preview: { hue: eventHue(ids, people, collection), lanes: eventLanes(ids, people, collection) } } : {}),
      });
    },
    [collections, people],
  );

  const menuFor = useCallback(
    (instance: Instance): ContextMenuItem[] => {
      const object = objectOf(instance);
      const attendees = object?.master.attendees ?? [];
      const day = dayOf(instance.start);
      const actions: EventMenuActions = {
        open: () => onOpen(instance.key),
        setFor: (ids) => change(instance, { for: ids }, { for: instance.for }, ids),
        setCar: (on) => change(instance, { car: on }, { car: !on }),
        writeGuests: () => {
          const to = attendees.map((a) => a.email).filter(Boolean);
          window.location.href = mailtoHref(to, instance.summary);
        },
        duplicate: () => void duplicateEvent(instance),
        copy: () => void copyEvent(instance),
        remove: (scope) => askDelete(instance, scope, attendees.length),
        assign: (person) => {
          if (person.role !== 'contact') return change(instance, { for: [person.id] }, { for: instance.for }, [person.id]);
          askHandoff([person.id], instance.plan?.legs ?? [])
            .then(() => {
              toastSuccess(`Asked ${person.name}, waiting for an answer`);
              useCareStore.getState().refresh();
            })
            .catch((error: unknown) => toastError(requestErrorMessage(error, `The ask to ${person.name} was not sent`)));
        },
        openCareDay: () => void navigate({ to: '/calendar', search: (prev) => ({ ...prev, date: day }) }),
        changeUsualWeek: () => void navigate({ to: '/settings/$section', params: { section: 'care-plan' } }),
      };
      return eventMenu(instance, { people, me, guests: attendees.length, repeating: isRepeating(instance, object), adult: people.find((p) => p.id === me)?.role === 'adult', actions });
    },
    [objectOf, onOpen, change, people, me, navigate],
  );

  return { menuFor };
}
