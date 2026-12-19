/**
 * @file answer.$token.tsx
 * @description The `/answer/$token` route: the page behind the Yes and I can't links of an e-mailed ask. Public: it works without a session, and `?a=yes` or `?a=no` marks the button the link was for.
 */
import { createFileRoute } from '@tanstack/react-router';
import { AnswerPage } from '@/features/helper/AnswerPage';

export const Route = createFileRoute('/answer/$token')({
  validateSearch: (search: Record<string, unknown>): { a?: 'yes' | 'no' } => (search.a === 'yes' || search.a === 'no' ? { a: search.a } : {}),
  component: function Answer() {
    const { token } = Route.useParams();
    const { a } = Route.useSearch();
    return <AnswerPage token={token} suggested={a} />;
  },
});
