/**
 * @file mail.replies.tsx
 * @description The `/mail/replies` route: Saved replies, the person's own and the Home mailbox's shared ones.
 */
import { createFileRoute } from '@tanstack/react-router';
import { SavedRepliesPage } from '@/features/mail/SavedRepliesPage';

export const Route = createFileRoute('/mail/replies')({ component: SavedRepliesPage });
