/**
 * @file mail.drafts.tsx
 * @description The `/mail/drafts` route: the person's unsent mails.
 */
import { createFileRoute } from '@tanstack/react-router';
import { DraftsPage } from '@/features/mail/DraftsPage';

export const Route = createFileRoute('/mail/drafts')({ component: DraftsPage });
