/**
 * @file invite.$token.tsx
 * @description The `/invite/$token` route: the page behind an invitation link. Public: it works without a session.
 */
import { createFileRoute } from '@tanstack/react-router';
import { InvitePage } from '@/features/onboarding/InvitePage';

export const Route = createFileRoute('/invite/$token')({
  component: function Invite() {
    const { token } = Route.useParams();
    return <InvitePage token={token} />;
  },
});
