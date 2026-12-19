/**
 * @file WelcomeStep.tsx
 * @description Onboarding step 1: "Welcome, Mila." with the person's avatar and the admin's name ("Jelle set up Harbour for your family"), one line on what the next minutes do and that nothing changes where mail, calendar and contacts live unless the person says so. The household's owner (the first admin, made by first run, HARBOUR_ADMIN_EMAIL or Yard's claim) set it up themself, so their card says that and that the others get the same steps when they accept their invitation.
 * Used by: OnboardingFlow.
 */
import type { Person } from '@/api';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { Ghost, Lead, Primary, StepFrame } from './StepFrame';

/** The lead of the card: who set Harbour up (the household's owner), and what comes now. */
function welcomeLead(me: Person, admin: Person | null): string {
  if (admin?.id === me.id) return 'You set up Harbour for your family. Now bring in your own mail, calendar and contacts. It takes about three minutes, and nothing changes where they live unless you say so. The others get the same steps when they accept their invitation.';
  const by = admin ? admin.name : 'Someone at home';
  return `${by} set up Harbour for your family. Let’s bring in your mail, calendar and contacts. It takes about three minutes, and nothing changes where they live unless you say so.`;
}

export function WelcomeStep({ me, admin, onNext, onLater }: { me: Person; admin: Person | null; onNext: () => void; onLater: () => void }) {
  return (
    <StepFrame step="welcome" title={`Welcome, ${me.name}.`} footer={<><Primary onClick={onNext}>Let’s start</Primary><Ghost onClick={onLater}>I’ll do this later</Ghost></>}>
      <div className="mt-2 flex flex-col gap-3.5">
        <PersonAvatar initial={me.initial} hue={me.hue} size={56} label={me.name} />
        <Lead>{welcomeLead(me, admin)}</Lead>
      </div>
    </StepFrame>
  );
}
