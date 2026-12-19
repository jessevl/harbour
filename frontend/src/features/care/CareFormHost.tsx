/**
 * @file CareFormHost.tsx
 * @description Shows the care form that is open (careFormStore) on Settings › Care plan as a dialog, a sheet on a phone. Closing a form clears the store, so Cancel, Done and the dialog's close all land back on the plan.
 * Used by: the plan page.
 */
import { useCallback, useEffect, useState } from 'react';
import { useCareFormStore, type AddCareSeed, type CareForm } from '@/stores/careFormStore';
import { useCareStore } from '@/stores/careStore';
import type { FormHost } from '@/ui/care/CareFormFrame';
import { SickForm } from '@/ui/care/SickForm';
import { SwapForm } from '@/ui/care/SwapForm';
import { AddCareForm } from './AddCareForm';
import { AwayForm } from './AwayForm';
import { PlaceForm } from './PlaceForm';
/** Add care starts once the places are in, so it opens on the right kind. */
function AddCare({ seed, onClose, host }: { seed: AddCareSeed; onClose: () => void; host: FormHost }) {
  const [ready, setReady] = useState(false);
  useEffect(() => {
    let live = true;
    void useCareStore
      .getState()
      .loadPlaces()
      .finally(() => live && setReady(true));
    return () => {
      live = false;
    };
  }, []);
  return ready ? <AddCareForm seed={seed} onClose={onClose} host={host} /> : null;
}

function FormOf({ form, onClose, host }: { form: CareForm; onClose: () => void; host: FormHost }) {
  switch (form.kind) {
    case 'add':
      return <AddCare seed={form.seed} onClose={onClose} host={host} />;
    case 'swap':
      return <SwapForm block={form.block} childName={form.childName} date={form.date} days={form.days} people={form.people} onClose={onClose} host={host} />;
    case 'sick':
      return <SickForm child={form.child} date={form.date} people={form.people} placeNames={form.placeNames} onClose={onClose} host={host} />;
    case 'away':
      return <AwayForm people={form.people} chosen={form.chosen} today={form.today} onClose={onClose} host={host} />;
    case 'place':
      return <PlaceForm place={form.place} places={form.places} kids={form.kids} onClose={onClose} host={host} />;
  }
}

export function CareFormHost() {
  const form = useCareFormStore((s) => s.form);
  const close = useCallback(() => useCareFormStore.getState().close(), []);
  // A form left open when the plan closes must not greet the next visit.
  useEffect(() => close, [close]);
  if (!form) return null;
  return <FormOf key={form.kind} form={form} onClose={close} host="dialog" />;
}
