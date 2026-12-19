/**
 * @file PlanPage.tsx
 * @description Settings › Care plan: the usual week per child, the helpers with their usual days, the Away card (everyone's away days), the care in the plan and the places as cards, on the wide Settings page. Add care and Add a place sit at the top; their forms, and a place's or a series' change, open as dialogs (CareFormHost), a sheet on a phone. The plan is for adults: anyone else, for whom the server says `403`, gets one line. The page starts the care store for the plan and stops it when it closes; a plan that could not be loaded says so with Try again. A link with `#usual-week`, `#helpers`, `#away` or `#place-<id>` scrolls to that part once the plan is in. The day-to-day handoffs are on the calendar.
 * Used by: the Settings route (shell/SettingsRoute), as a lazy chunk.
 */
import { LineIcon } from '@frameer/icons/LineIcon';
import { useEffect, useMemo } from 'react';
import { useLocation } from '@tanstack/react-router';
import { nowIn } from '@/lib/calendarDates';
import { schoolYear } from '@/lib/carePlaces';
import { useAuthStore } from '@/stores/authStore';
import { useCareStore } from '@/stores/careStore';
import { useHouseholdStore } from '@/stores/householdStore';
import { OUTLINE } from '@/ui/care/careClasses';
import { peopleById as indexPeople } from '@/ui/care/careWords';
import { LoadFailed } from '@/ui/LoadState';
import { AddCareButton } from './AddCareButton';
import { CareFormHost } from './CareFormHost';
import { CareSeriesList } from './CareSeriesList';
import { AwayCard } from './AwayCard';
import { HelperCard } from './HelperCard';
import { PlaceCard } from './PlaceCard';
import { useOpenCareForm } from './useCareForm';
import { UsualWeek } from './UsualWeek';

const NOTE = 'text-sm text-[var(--ink-2)]';

function AddPlace({ onClick }: { onClick: () => void }) {
  return (
    <button type="button" onClick={onClick} className={`${OUTLINE} max-sm:h-11`}>
      <LineIcon name="school" size={18} />
      Add a place
    </button>
  );
}

function Body() {
  const household = useHouseholdStore((s) => s.household);
  const me = useAuthStore((s) => s.me?.id ?? null);
  const { plan, places, forbidden, failed } = useCareStore();
  const openForm = useOpenCareForm();
  const tz = household?.timeZone ?? 'Europe/Amsterdam';
  const today = nowIn(tz).date;
  const householdPeople = household?.people;
  const people = useMemo(() => householdPeople ?? [], [householdPeople]);
  const index = useMemo(() => indexPeople(people), [people]);
  const adult = people.find((p) => p.id === me)?.role === 'adult';
  const kids = useMemo(() => people.filter((p) => p.role === 'kid'), [people]);
  const helpers = people.filter((p) => p.role === 'contact');
  const awayPeople = useMemo(() => people.filter((p) => p.role === 'adult' || p.role === 'contact'), [people]);
  const placeNames = useMemo(() => new Map(places.map((p) => [p.id, p.name])), [places]);

  useEffect(() => useCareStore.getState().startPlan(), []);

  // A link may name a part of the plan (the usual week, the helpers, a place's card).
  const { hash } = useLocation();
  // A place's card comes with the places, which may answer after the plan: their count asks again.
  const loaded = plan !== null;
  useEffect(() => {
    const id = hash.replace(/^#/, '');
    if (loaded && id) document.getElementById(id)?.scrollIntoView({ block: 'center' });
  }, [loaded, places.length, hash]);

  if (forbidden || (household && me && !adult)) return <p className={NOTE} data-testid="care-plan-adults">The care plan is for adults.</p>;
  if (!plan) {
    if (failed) return <LoadFailed message="The plan could not be loaded." offline="Not on this device yet. The plan comes when you are back online." onRetry={() => useCareStore.getState().retryPlan()} />;
    return (
      <p role="status" className={NOTE}>
        Loading the plan…
      </p>
    );
  }

  const parts = [`School year ${schoolYear(today)}`, `${plan.careDaysPerWeek} care days a week`, `${places.length} ${places.length === 1 ? 'place' : 'places'}`, `${helpers.length} ${helpers.length === 1 ? 'contact' : 'contacts'}`];

  return (
    <div className="@container flex flex-col gap-3.5" data-testid="care-plan">
      <div className="flex flex-wrap items-center gap-2">
        <AddCareButton />
        <AddPlace onClick={() => openForm({ kind: 'place', place: null, places, kids })} />
        <p className="ml-auto text-[12.5px] text-[var(--ink-2)] max-sm:ml-0 max-sm:w-full" data-testid="care-status">
          {parts.join(' · ')}
        </p>
      </div>
      <div className="grid grid-cols-1 gap-3.5 @[720px]:grid-cols-[minmax(0,1.45fr)_minmax(0,1fr)]" data-testid="care-plan-columns">
        <UsualWeek plan={plan} kids={kids} people={index} helpers={helpers.map((h) => h.id)} canEdit={adult} />
        <div className="flex min-w-0 flex-col gap-3.5">
          <HelperCard plan={plan} helpers={helpers} people={index} />
          <AwayCard away={plan.away ?? []} candidates={awayPeople} people={index} me={me} canEdit={adult} today={today} />
        </div>
      </div>
      <CareSeriesList plan={plan} places={places} people={index} canEdit={adult} today={today} />
      <div className="grid gap-3.5" style={{ gridTemplateColumns: 'repeat(auto-fit, minmax(250px, 1fr))' }} aria-label="Places" role="group">
        {places.map((place) => (
          <PlaceCard key={place.id} place={place} entry={plan.places.find((p) => p.place === place.id)} people={index} placeNames={placeNames} canEdit={adult} onEdit={() => openForm({ kind: 'place', place, places, kids })} />
        ))}
      </div>
      <CareFormHost />
    </div>
  );
}

export function PlanPage() {
  const household = useHouseholdStore((s) => s.household);
  if (!household) return <p role="status" className={NOTE}>Loading the household…</p>;
  return <Body />;
}
