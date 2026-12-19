/**
 * @file onboarding.tsx
 * @description The `/onboarding` route: the first-run flow of a new adult. Google's sign-in comes back here with `?flow=<id>`, which the flow reads to pick up at the sign-in. The root layout shows it without the shell.
 */
import { createFileRoute } from '@tanstack/react-router';
import { OnboardingFlow } from '@/features/onboarding/OnboardingFlow';

export const Route = createFileRoute('/onboarding')({
  validateSearch: (search: Record<string, unknown>): { flow?: string } => (typeof search.flow === 'string' && search.flow !== '' ? { flow: search.flow } : {}),
  component: function Onboarding() {
    const { flow } = Route.useSearch();
    return <OnboardingFlow returnedFlow={flow ?? ''} />;
  },
});
