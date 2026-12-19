/**
 * @file contacts.index.tsx
 * @description The `/contacts` page: the list and the open card (the People tab on a phone).
 */
import { createFileRoute } from '@tanstack/react-router';
import { ContactsPage } from '@/features/contacts/ContactsPage';

export const Route = createFileRoute('/contacts/')({ component: ContactsPage });
