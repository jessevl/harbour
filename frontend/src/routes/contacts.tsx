/**
 * @file contacts.tsx
 * @description The `/contacts` layout route: it starts the address book's sync for the pane and the pages below it (the list, New contact, Duplicates). The router splits it into its own chunk, so the contacts sync layer stays out of the entry bundle.
 */
import { createFileRoute } from '@tanstack/react-router';
import { ContactsLayout } from '@/features/contacts/ContactsLayout';

export const Route = createFileRoute('/contacts')({
  component: ContactsLayout,
  loader: () => {
    void import('@/sync/warm').then((m) => m.warmContacts());
  },
});
