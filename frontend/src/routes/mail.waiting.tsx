/**
 * @file mail.waiting.tsx
 * @description The `/mail/waiting` route: the threads Harbour is waiting on a reply for ("Remind me if no reply"), each with Cancel.
 */
import { createFileRoute } from '@tanstack/react-router';
import { WaitingPage } from '@/features/mail/WaitingPage';

export const Route = createFileRoute('/mail/waiting')({ component: WaitingPage });
