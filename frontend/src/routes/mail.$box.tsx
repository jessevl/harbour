/**
 * @file mail.$box.tsx
 * @description The `/mail/$box` route (`inbox`, `sent`, `archive`, `spam`, `trash`): a box of All accounts beside the open thread, which `/mail/$box/$threadId` names. The page reads both from the path; the loader starts the box's fetch (on a hover, too).
 */
import { createFileRoute } from '@tanstack/react-router';
import { MailPage } from '@/features/mail/MailPage';
import { warmMail } from '@/stores/mailWarm';

export const Route = createFileRoute('/mail/$box')({ loader: ({ params }) => warmMail({ box: params.box }), component: MailPage });
