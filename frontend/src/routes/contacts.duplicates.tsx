/**
 * @file contacts.duplicates.tsx
 * @description The `/contacts/duplicates` page: cards that share an e-mail address or number, with merge.
 */
import { createFileRoute } from '@tanstack/react-router';
import { DuplicatesPage } from '@/features/contacts/DuplicatesPage';

export const Route = createFileRoute('/contacts/duplicates')({ component: DuplicatesPage });
