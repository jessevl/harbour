/**
 * @file mail.folders.$folderId.$threadId.tsx
 * @description The `/mail/folders/$folderId/$threadId` route: a thread open in a folder. It draws nothing itself; the folder's page reads the thread id from the path. The loader starts the thread's fetch (on a hover, too).
 */
import { createFileRoute } from '@tanstack/react-router';
import { warmMail } from '@/stores/mailWarm';

export const Route = createFileRoute('/mail/folders/$folderId/$threadId')({ loader: ({ params }) => warmMail({ folder: params.folderId, thread: params.threadId }), component: () => null });
