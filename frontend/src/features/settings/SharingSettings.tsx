/**
 * @file SharingSettings.tsx
 * @description Settings › Who sees what: for each calendar of yours in Harbour, how much each person sees of your events (WhoSees: a row per viewer with the level on it, and the day as each sees it). With more than one calendar a choice above picks which. A work feed's own "who sees what" is on its row under Calendars.
 * Used by: the settings page.
 */
import { useEffect, useState } from 'react';
import { Segmented } from '@frameer/components';
import { getMyCalendars, type MyCalendar } from '@/api/visibilityApi';
import { nowIn } from '@/lib/calendarDates';
import { useHouseholdStore } from '@/stores/householdStore';
import { useMePerson } from '@/stores/mePerson';
import { Note } from '@frameer/settings';
import { WhoSees } from './WhoSees';

export function SharingSettings() {
  const me = useMePerson();
  const tz = useHouseholdStore((s) => s.household?.timeZone ?? 'Europe/Amsterdam');
  const [calendars, setCalendars] = useState<MyCalendar[] | null>(null);
  const [failed, setFailed] = useState(false);
  const [chosen, setChosen] = useState<string | null>(null);
  const meId = me?.id ?? '';

  useEffect(() => {
    if (!meId) return;
    let live = true;
    void getMyCalendars(meId)
      .then((list) => live && setCalendars(list))
      .catch(() => {
        if (!live) return;
        setCalendars([]);
        setFailed(true);
      });
    return () => {
      live = false;
    };
  }, [meId]);

  const open = calendars?.find((c) => c.id === chosen) ?? calendars?.[0];
  return (
    <div className="space-y-5" data-testid="sharing-settings">
      {calendars === null ? (
        <Note role="status">Loading your calendars…</Note>
      ) : failed ? (
        <Note role="alert">Your calendars could not be loaded. Try again in a moment.</Note>
      ) : !open ? (
        <Note>You have no calendar of your own in Harbour yet.</Note>
      ) : (
        <>
          {calendars.length > 1 ? <Segmented label="Calendar" options={calendars.map((c) => ({ id: c.id, label: c.name }))} value={open.id} onChange={setChosen} className="max-sm:h-[50px] max-sm:[&>[role=radio]]:min-w-11" /> : null}
          <WhoSees key={open.id} collection={open.id} me={meId} today={nowIn(tz).date} />
        </>
      )}
    </div>
  );
}
