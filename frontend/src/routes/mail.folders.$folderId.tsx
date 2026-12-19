/**
 * @file mail.folders.$folderId.tsx
 * @description The `/mail/folders/$folderId` route: a folder's threads beside the open thread (`/mail/folders/$folderId/$threadId`). The loader starts the folder's fetch (on a hover, too).
 */
import { createFileRoute } from '@tanstack/react-router';
import { MailPage } from '@/features/mail/MailPage';
import { warmMail } from '@/stores/mailWarm';

export const Route = createFileRoute('/mail/folders/$folderId')({ loader: ({ params }) => warmMail({ folder: params.folderId }), component: MailPage });
