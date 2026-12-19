/**
 * @file mail.scheduled.tsx
 * @description The `/mail/scheduled` route: mail waiting for its time, and mail that did not go.
 */
import { createFileRoute } from '@tanstack/react-router';
import { ScheduledPage } from '@/features/mail/ScheduledPage';

export const Route = createFileRoute('/mail/scheduled')({ component: ScheduledPage });
