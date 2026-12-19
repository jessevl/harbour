/**
 * @file ContactsLayout.tsx
 * @description The parent of the contacts routes (`/contacts`, `/contacts/new`, `/contacts/duplicates`): it starts the contacts store for the household's people, so the pane and the page share one sync and one set of topics, starts it again on Try again after a failed load, and stops it when the person leaves Contacts. The device's copy of the books shows first, so the screens are not empty while the server answers.
 * Used by: the `/contacts` route, as a lazy chunk.
 */
import { useEffect } from 'react';
import { Outlet } from '@tanstack/react-router';
import { useContactsStore } from '@/stores/contactsStore';
import { useHouseholdStore } from '@/stores/householdStore';

export function ContactsLayout() {
  const people = useHouseholdStore((s) => s.household?.people);
  // Keyed by id so a renamed person does not restart the sync.
  const key = people?.map((p) => p.id).join(',') ?? '';
  const attempt = useContactsStore((s) => s.attempt);
  useEffect(() => {
    if (!people) return;
    return useContactsStore.getState().start(people);
  }, [key, attempt]); // eslint-disable-line react-hooks/exhaustive-deps -- restart on the ids, not on every household update
  if (!people) return <p role="status" className="px-6 py-8 text-sm text-[var(--ink-2)]">Loading the household…</p>;
  return <Outlet />;
}
