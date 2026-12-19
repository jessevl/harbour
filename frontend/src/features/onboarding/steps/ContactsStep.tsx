/**
 * @file ContactsStep.tsx
 * @description Onboarding step 4: "And your contacts?": keep them at the provider, move them into Harbour (copied once, the provider's copy left alone) or start fresh. Keep and move are offered only where the provider has contacts.
 * Used by: OnboardingFlow.
 */
import { ChromeIcon } from '@frameer/components';
import { HarbourMark } from '@/brand/HarbourMark';
import { canContinue, contactsOptions, type Choices, type ContactsChoice } from '../onboardingState';
import { Badge, Ghost, Lead, Note, Primary, Row, StepFrame } from './StepFrame';

function glyph(id: ContactsChoice) {
  if (id === 'keep') return <Badge><ChromeIcon name="user" className="h-5 w-5" /></Badge>;
  if (id === 'move') return <HarbourMark size={32} variant="flat" />;
  return <Badge><ChromeIcon name="plus" className="h-5 w-5" /></Badge>;
}

export function ContactsStep({ choices, onChange, onNext, onBack, onLater }: { choices: Choices; onChange: (contacts: ContactsChoice) => void; onNext: () => void; onBack: () => void; onLater: () => void }) {
  return (
    <StepFrame
      step="contacts"
      title="And your contacts?"
      footer={
        <>
          <Primary onClick={onNext} disabled={!canContinue('contacts', choices)}>Continue</Primary>
          <Ghost onClick={onBack}>Back</Ghost>
          <Ghost onClick={onLater}>I’ll do this later</Ghost>
        </>
      }
    >
      <Lead>The family book is already here. This is about your own people.</Lead>
      <div role="radiogroup" aria-label="Where your contacts live" className="flex flex-col gap-2">
        {contactsOptions(choices).map((option) => (
          <Row key={option.id} badge={glyph(option.id)} title={option.title} sub={option.sub} on={choices.contacts === option.id} onClick={() => onChange(option.id)} />
        ))}
      </div>
      <Note>Moving leaves the provider’s copy alone, so nothing is lost. Your phone can sync Harbour contacts afterwards; we’ll show you how.</Note>
    </StepFrame>
  );
}
