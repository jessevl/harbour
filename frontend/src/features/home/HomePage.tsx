/**
 * @file HomePage.tsx
 * @description The family home page at `/home`, without the shell: the day in large type, a lane per person on their hue (their next item and its time, "· M" for who takes them), the dinner row, the open question as a dashed coral card that leads into the app (adults only; the server leaves it out for kids), the Harbour mark at the foot and "Signed in as Jelle · Switch", because the laptop is shared. The server answers as the family-page viewer under the signed-in person, so a kid sees no more here than in their own app. Care lines (school till 15:00, who takes whom) come from the answer. Refreshes on realtime and every 5 minutes (useHome).
 * Used by: the `/home` route, shown by the root layout in place of the shell.
 */
import { useMemo } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { AppLink } from '@frameer/shell/AppLink';
import type { HomeAnswer } from '@/api/homeApi';
import { HarbourMark } from '@/brand/HarbourMark';
import { longDayLabel } from '@/lib/calendarDates';
import { dinnerWords, laneOf, questionLink } from '@/lib/homeLanes';
import { hueVar } from '@/lib/hue';
import { useAuthStore } from '@/stores/authStore';
import { useHouseholdStore, selectPeople } from '@/stores/householdStore';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { useHome } from './useHome';

const ACTION = 'inline-flex h-11 flex-shrink-0 items-center rounded-full bg-[var(--coral-strong)] px-4 text-sm font-semibold text-[var(--color-button-primary-text)] outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

function Lanes({ answer }: { answer: HomeAnswer }) {
  const people = useHouseholdStore(selectPeople);
  const lanes = answer.people.flatMap((entry) => {
    const person = people.find((p) => p.id === entry.user);
    return person ? [{ person, lane: laneOf(entry, people) }] : [];
  });
  return (
    <ul aria-label="Where everyone is" data-testid="home-lanes" className="grid grid-cols-[repeat(auto-fit,minmax(150px,1fr))] gap-3 max-sm:grid-cols-2">
      {lanes.map(({ person, lane }) => (
        <li
          key={person.id}
          data-lane={person.id}
          className="flex min-w-0 flex-col gap-1.5 rounded-[14px] p-3.5 text-[15px]"
          style={{ background: hueVar(person.hue, 'fill'), color: hueVar(person.hue, 'ink') }}
        >
          <PersonAvatar initial={person.initial} hue={person.hue} size={26} />
          <span className="sr-only">{person.name}: </span>
          <b className="font-semibold [overflow-wrap:anywhere]">{lane.what}</b>
          <span className="text-[13.5px]">{lane.when}</span>
        </li>
      ))}
    </ul>
  );
}

function Question({ answer }: { answer: HomeAnswer }) {
  if (!answer.question) return null;
  const link = questionLink(answer.question);
  return (
    <section aria-label="Open question" data-testid="home-question" className="flex items-center gap-3 rounded-[var(--radius-list)] border-[1.5px] border-dashed border-[var(--coral-line)] bg-[var(--paper)] px-4 py-3.5">
      <span className="flex h-[30px] w-[30px] flex-shrink-0 items-center justify-center rounded-lg bg-[var(--paper-3)] text-[var(--ink-2)]">
        <LineIcon name="meal" size={18} inherit />
      </span>
      <div className="min-w-0 flex-1">
        <div className="text-[15px] font-semibold">{answer.question.text}</div>
        {answer.question.date ? <div className="text-[13px] text-[var(--ink-2)]">{longDayLabel(answer.question.date)}</div> : null}
      </div>
      <AppLink href={link.href} className={ACTION}>
        {link.label}
      </AppLink>
    </section>
  );
}

export function HomePage({ date }: { date: string }) {
  const { answer, loading, failed } = useHome(date);
  const people = useHouseholdStore(selectPeople);
  const me = useAuthStore((s) => s.me);
  const signOut = useAuthStore((s) => s.signOut);
  const dinner = useMemo(() => (answer ? dinnerWords(answer.dinner, people) : null), [answer, people]);

  return (
    <main className="mx-auto flex min-h-dvh w-full max-w-[1000px] flex-col gap-5 px-6 pb-8 pt-8 max-sm:px-4 max-sm:pt-5" data-testid="home-page">
      <header className="flex flex-wrap items-baseline gap-x-3">
        <h1 className="text-[34px] font-bold leading-tight tracking-[-0.02em] max-sm:text-[26px]" data-testid="home-date">
          {answer ? longDayLabel(answer.date) : 'The family'}
        </h1>
      </header>

      {answer ? (
        <>
          <Lanes answer={answer} />
          <div className="flex min-h-[48px] items-center gap-3 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] px-4 text-[15px]" data-testid="home-dinner">
            <span className="text-[var(--ink-2)]">
              <LineIcon name="meal" size={18} inherit />
            </span>
            <span className="text-[var(--ink-2)]">Dinner</span>
            <span className="ml-auto font-medium">{dinner ?? 'Not planned'}</span>
          </div>
          <Question answer={answer} />
        </>
      ) : (
        <p role="status" className="text-base text-[var(--ink-2)]">
          {loading ? 'Loading the family’s day…' : failed === 403 ? 'The family page is for the family. Sign in as one of them.' : 'Harbour could not load the family’s day. Reload to try again.'}
        </p>
      )}

      <footer className="mt-auto flex items-center justify-between gap-3 pt-6 text-[13px] text-[var(--ink-2)]">
        <span className="flex items-center gap-2">
          <HarbourMark size={22} variant="flat" />
          Harbour
        </span>
        <span data-testid="home-signed-in">
          Signed in as {me?.name ?? 'you'} ·{' '}
          <button type="button" onClick={signOut} className="rounded-sm underline underline-offset-2 outline-none hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
            Switch
          </button>
        </span>
      </footer>
    </main>
  );
}
