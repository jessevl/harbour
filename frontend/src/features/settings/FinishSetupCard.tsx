/**
 * @file FinishSetupCard.tsx
 * @description The "Finish setting up" row at the top of Settings › Profile: shown to an adult whose onboarding is saved and not done (put off with "I'll do this later", or offered and not finished), it opens /onboarding, which resumes at the saved step. Nothing shows once onboarding is done.
 * Used by: ProfileSettings.
 */
import { useNavigate } from '@tanstack/react-router';
import { useMePerson } from '@/stores/mePerson';
import { offersFinishing, useOnboardingProgress } from '@/stores/onboardingStore';
import { Group, Row } from '@frameer/settings';
import { SAVE_BUTTON } from '@frameer/settings';

export function FinishSetupCard() {
  const navigate = useNavigate();
  const me = useMePerson();
  const progress = useOnboardingProgress(me?.id ?? '');
  if (!offersFinishing(progress, me?.role)) return null;
  const started = progress !== null && progress.step !== 'welcome';
  return (
    <Group label="Finish setting up" testId="finish-setup">
      <Row
        line="flag"
        label="Finish setting up"
        hint={started ? 'Harbour kept your place.' : 'Mail, calendar and contacts, about three minutes.'}
        control={
          <button type="button" className={SAVE_BUTTON} onClick={() => void navigate({ to: '/onboarding' })}>
            {started ? 'Pick up where I was' : 'Start'}
          </button>
        }
      />
    </Group>
  );
}
