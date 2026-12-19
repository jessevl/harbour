/**
 * @file DoneStep.tsx
 * @description Onboarding step 6: "You're in." What was connected, as a list that keeps moving while the import runs (Mail, Calendar, and Contacts with "Moving 214 of 312" while the move job runs), then the one privacy question to finish: what the family sees of the calendar just connected (Busy, Titles or Everything; the kids always see busy only), saved as soon as it is picked on that connector only; every other connected calendar keeps its own level, changed in Settings. "Open Harbour" ends onboarding; "Set up my phone too" makes a device password first.
 * Used by: OnboardingFlow.
 */
import { useEffect, useState, type ReactNode } from 'react';
import { ChromeIcon } from '@frameer/components';
import { listConnectors, patchConnector, subscribeConnectors } from '@/api/connectorsApi';
import type { Connector, FamilyLevel } from '@/api/connectorsTypes';
import { newestCalendarConnector } from '@/lib/connectors';
import { requestErrorMessage } from '@/stores/authStore';
import { flowErrorWords, providerName, type Choices } from '../onboardingState';
import { Ghost, Primary, Problem, StepFrame } from './StepFrame';

/** About three minutes of one-second polls; the realtime topic does the rest. */
const MAX_POLLS = 180;

/** The signed-in person's connectors, kept fresh while a move runs. `moved` turns true once a move was seen to end. */
function useOwnConnectors(personId: string): { connectors: Connector[]; loaded: boolean; sawMove: boolean } {
  const [connectors, setConnectors] = useState<Connector[]>([]);
  const [loaded, setLoaded] = useState(false);
  const [sawMove, setSawMove] = useState(false);
  useEffect(() => {
    let cancelled = false;
    let polls = 0;
    const load = () => {
      listConnectors()
        .then((all) => {
          if (cancelled) return;
          const mine = all.filter((c) => c.user === personId);
          setConnectors(mine);
          setLoaded(true);
          if (mine.some((c) => c.moving !== null)) setSawMove(true);
        })
        .catch(() => undefined);
    };
    load();
    const timer = window.setInterval(() => {
      polls += 1;
      if (polls > MAX_POLLS) window.clearInterval(timer);
      else load();
    }, 1000);
    const off = subscribeConnectors(load);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
      off();
    };
  }, [personId]);
  return { connectors, loaded, sawMove };
}

type RowState = 'done' | 'busy' | 'problem';

function ResultRow({ title, state, children }: { title: string; state: RowState; children: ReactNode }) {
  return (
    <li className="flex min-h-[46px] items-center gap-3 px-3.5">
      {state === 'busy' ? (
        <span className="h-[22px] w-[22px] flex-none animate-spin rounded-full border-2 border-[var(--line-2)] border-t-[var(--coral)]" aria-hidden="true" />
      ) : state === 'done' ? (
        <span className="grid h-[22px] w-[22px] flex-none place-items-center rounded-full bg-[var(--coral)] text-white" aria-hidden="true">
          <ChromeIcon name="check" className="h-3.5 w-3.5" />
        </span>
      ) : (
        <span className="grid h-[22px] w-[22px] flex-none place-items-center rounded-full bg-[var(--paper-3)] text-[var(--ink)]" aria-hidden="true">
          <ChromeIcon name="info" className="h-3.5 w-3.5" />
        </span>
      )}
      <span className="text-sm font-medium text-[var(--ink)]">{title}</span>
      <span className="ml-auto text-right text-[13px] text-[var(--ink-2)]">{children}</span>
    </li>
  );
}

const LEVELS: Array<{ id: FamilyLevel; label: string }> = [
  { id: 'busy', label: 'Busy' },
  { id: 'titles', label: 'Titles' },
  { id: 'everything', label: 'Everything' },
];

export function DoneStep({ personId, choices, onLevel, onOpen, onPhone }: { personId: string; choices: Choices; onLevel: (level: FamilyLevel) => void; onOpen: () => void; onPhone: () => void }) {
  const { connectors, loaded, sawMove } = useOwnConnectors(personId);
  const [error, setError] = useState('');
  const own = connectors.filter((c) => c.provider !== 'ics');
  const primary = own.find((c) => c.permissions.mail) ?? own[0];
  const calendars = own.filter((c) => c.permissions.calendar !== 'none');
  const newest = newestCalendarConnector(own);
  const moving = own.find((c) => c.moving !== null)?.moving ?? null;
  const mailProblem = choices.problems.primary === 'mail';
  const mailAddress = choices.mail === 'other' && choices.problems.mail === undefined && choices.finished.includes('mail') ? choices.address : '';

  const pick = async (level: FamilyLevel) => {
    setError('');
    onLevel(level);
    try {
      if (newest) await patchConnector(newest.id, { familyLevel: level });
    } catch (cause) {
      setError(requestErrorMessage(cause, 'Harbour could not save that.'));
    }
  };

  const rows: ReactNode[] = [];
  if (mailProblem) {
    rows.push(<ResultRow key="mail" title="Mail" state="problem">Needs another look</ResultRow>);
  } else if (primary?.permissions.mail) {
    rows.push(<ResultRow key="mail" title="Mail" state="done">{primary.label}</ResultRow>);
  } else if (mailAddress) {
    rows.push(<ResultRow key="mail" title="Mail" state="done">{mailAddress}</ResultRow>);
  }
  for (const choice of choices.calendar) {
    if (choice === 'same' && calendars[0]) {
      const count = calendars[0].collections.filter((c) => c.kind === 'calendar' && c.selected).length;
      rows.push(<ResultRow key="cal-same" title="Calendar" state="done">{calendars[0].label}{count > 0 ? `, ${count} ${count === 1 ? 'calendar' : 'calendars'}` : ''}</ResultRow>);
    } else if (choice === 'harbour') {
      rows.push(<ResultRow key="cal-harbour" title="Calendar" state="done">Your own, in Harbour</ResultRow>);
    } else if (choice === 'another' && choices.finished.includes('another')) {
      rows.push(<ResultRow key="cal-another" title="Calendar" state="done">{calendars.length > 1 ? (calendars[calendars.length - 1]?.label ?? 'Another account') : 'Another account'}</ResultRow>);
    } else if (choice === 'link' && choices.finished.includes('link')) {
      rows.push(<ResultRow key="cal-link" title="Calendar" state="done">Link added</ResultRow>);
    }
  }
  if (choices.contacts === 'move' && primary) {
    const isMoving = moving !== null || (loaded && !sawMove && choices.problems.primary !== 'move');
    rows.push(
      choices.problems.primary === 'move' ? (
        <ResultRow key="contacts" title="Contacts" state="problem">Not moved yet</ResultRow>
      ) : (
        <ResultRow key="contacts" title="Contacts" state={isMoving ? 'busy' : 'done'}>
          {moving ? `Moving ${moving.done} of ${moving.total}` : isMoving ? 'Getting ready to move' : `Moved from ${providerName(choices)}`}
        </ResultRow>
      ),
    );
  } else if (choices.contacts === 'keep' && primary) {
    rows.push(<ResultRow key="contacts" title="Contacts" state="done">Kept in {providerName(choices)}</ResultRow>);
  } else if (choices.contacts === 'fresh') {
    rows.push(<ResultRow key="contacts" title="Contacts" state="done">An empty address book</ResultRow>);
  }

  return (
    <StepFrame step="done" title="You’re in." footer={<><Primary onClick={onOpen}>Open Harbour</Primary><Ghost onClick={onPhone}>Set up my phone too</Ghost></>}>
      {mailProblem ? <Problem>{flowErrorWords('mail')}</Problem> : null}
      {choices.problems.primary === 'move' ? <Problem>{flowErrorWords('move')}</Problem> : null}
      {rows.length > 0 ? (
        <ul aria-label="What was connected" className="m-0 list-none overflow-clip rounded-[var(--radius-list)] border border-[var(--line)] p-0 [&>li+li]:border-t [&>li+li]:border-[var(--line)]">
          {rows}
        </ul>
      ) : null}
      {newest ? (
        <div className="flex flex-col gap-2">
          <div id="family-sees" className="text-[14.5px] font-semibold text-[var(--ink)]">What should the family see of your calendar?</div>
          <div role="radiogroup" aria-labelledby="family-sees" className="flex gap-1 rounded-full bg-[var(--paper-3)] p-1">
            {LEVELS.map((level) => (
              <button
                key={level.id}
                type="button"
                role="radio"
                aria-checked={choices.level === level.id}
                onClick={() => void pick(level.id)}
                className={`h-[38px] flex-1 rounded-full text-sm font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${choices.level === level.id ? 'bg-[var(--paper)] text-[var(--ink)] shadow-[var(--shadow-card)]' : 'text-[var(--ink-2)]'}`}
              >
                {level.label}
              </button>
            ))}
          </div>
          <div className="text-[12.5px] leading-[1.45] text-[var(--ink-2)]">The kids always see busy only. Each calendar you connect keeps its own; change it later in Settings.</div>
          {error ? <Problem>{error}</Problem> : null}
        </div>
      ) : null}
    </StepFrame>
  );
}
