/**
 * @file mail.$box.$threadId.tsx
 * @description The `/mail/$box/$threadId` route: a thread open in a box. It draws nothing itself; the parent route's page reads the thread id from the path. The loader starts the thread's fetch (on a hover, too).
 */
import { createFileRoute } from '@tanstack/react-router';
import { warmMail } from '@/stores/mailWarm';

export const Route = createFileRoute('/mail/$box/$threadId')({ loader: ({ params }) => warmMail({ box: params.box, thread: params.threadId }), component: () => null });
