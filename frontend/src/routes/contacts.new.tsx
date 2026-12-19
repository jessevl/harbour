/**
 * @file contacts.new.tsx
 * @description The `/contacts/new` page: New contact or home, with the paste box and the Import tab.
 */
import { createFileRoute } from '@tanstack/react-router';
import { NewContactPage } from '@/features/contacts/NewContactPage';

export const Route = createFileRoute('/contacts/new')({ component: NewContactPage });
