/**
 * @file mail.index.tsx
 * @description The `/mail` index: leads to the Inbox of All accounts, where the phone's Mail tab and the rail open. `/mail?draft=<id>` opens that prepared draft in compose (the care sick sheet and its gap pages link there).
 */
import { createFileRoute, redirect } from '@tanstack/react-router';

export const Route = createFileRoute('/mail/')({
  validateSearch: (search: Record<string, unknown>): { draft?: string } => (typeof search.draft === 'string' && search.draft !== '' ? { draft: search.draft } : {}),
  beforeLoad: ({ search }) => {
    if (search.draft) throw redirect({ to: '/mail/compose/$draftId', params: { draftId: search.draft }, replace: true });
    throw redirect({ to: '/mail/$box', params: { box: 'inbox' }, replace: true });
  },
});
