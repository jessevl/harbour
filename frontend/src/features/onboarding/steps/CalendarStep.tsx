/**
 * @file CalendarStep.tsx
 * @description Onboarding step 3: "And your calendar?", pick all that apply: the account just picked for mail (marked "Likely" and ticked), a new calendar in Harbour, a Google or iCloud account (saying when Google waits for the admin), a link to a calendar. "I don't use a calendar" continues with none.
 * Used by: OnboardingFlow.
 */
import { ChromeIcon } from '@frameer/components';
import { HarbourMark } from '@/brand/HarbourMark';
import { calendarOptions, toggleCalendar, type CalendarChoice, type Choices, type Providers } from '../onboardingState';
import { Badge, Ghost, Lead, Primary, Row, StepFrame } from './StepFrame';

function glyph(id: CalendarChoice) {
  switch (id) {
    case 'harbour':
      return <HarbourMark size={32} variant="flat" />;
    case 'link':
      return <Badge><ChromeIcon name="link" className="h-5 w-5" /></Badge>;
    case 'another':
      return <Badge><ChromeIcon name="layers" className="h-5 w-5" /></Badge>;
    default:
      return <Badge><ChromeIcon name="calendarDays" className="h-5 w-5" /></Badge>;
  }
}

export function CalendarStep({ choices, providers, onChange, onNext, onNone, onBack, onLater }: { choices: Choices; providers: Providers; onChange: (calendar: CalendarChoice[]) => void; onNext: () => void; onNone: () => void; onBack: () => void; onLater: () => void }) {
  return (
    <StepFrame
      step="calendar"
      title="And your calendar?"
      footer={
        <>
          <Primary onClick={onNext} disabled={choices.calendar.length === 0}>Continue</Primary>
          <Ghost onClick={onNone}>I don’t use a calendar</Ghost>
          <Ghost onClick={onBack}>Back</Ghost>
          <Ghost onClick={onLater}>I’ll do this later</Ghost>
        </>
      }
    >
      <Lead>Pick all that apply.</Lead>
      <div role="group" aria-label="Where your calendar is" className="flex flex-col gap-2">
        {calendarOptions(choices, providers).map((option) => (
          <Row key={option.id} multi badge={glyph(option.id)} title={option.title} sub={option.sub} tag={option.likely ? 'Likely' : undefined} on={choices.calendar.includes(option.id)} onClick={() => onChange(toggleCalendar(choices.calendar, option.id))} />
        ))}
      </div>
    </StepFrame>
  );
}
