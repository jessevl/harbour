/**
 * @file mail.print.$threadId.tsx
 * @description The `/mail/print/$threadId` route: a thread laid out for paper and the browser's print dialog.
 */
import { createFileRoute } from '@tanstack/react-router';
import { MailPrintRoute } from '@/features/mail/MailPrintView';

export const Route = createFileRoute('/mail/print/$threadId')({ component: MailPrintRoute });
