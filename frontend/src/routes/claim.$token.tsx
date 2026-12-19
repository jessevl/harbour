/**
 * @file claim.$token.tsx
 * @description The `/claim/$token` route: the page behind the setup claim link. Public: it works without a session.
 */
import { createFileRoute } from '@tanstack/react-router';
import { ClaimPage } from '@/features/onboarding/ClaimPage';

export const Route = createFileRoute('/claim/$token')({
  component: function Claim() {
    const { token } = Route.useParams();
    return <ClaimPage token={token} />;
  },
});
