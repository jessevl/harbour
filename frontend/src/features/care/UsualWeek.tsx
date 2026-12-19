/**
 * @file UsualWeek.tsx
 * @description The usual week of the plan: per child and weekday, a morning and an afternoon, each a piece on its kind's hue with the kind's drawing; a full day is one piece across both. The plan fills every week of the school year, or alternates week A and week B when it has both; holidays, study days and closed days come from the places. Each piece is named for assistive technology ("Nina, Tuesday, afternoon: Oma and Opa at ours"). A household without children says where they are added (Settings › People); children without a usual week get Add care (for an adult).
 * Used by: the plan page.
 */
import { LineIcon } from '@frameer/icons/LineIcon';
import { useState } from 'react';
import { useIsMobile } from '@frameer/shell/useShellMode';
import type { CarePlan } from '@/api/careTypes';
import type { Person } from '@/api/types';
import type { CareKindId } from '@/generated/careKinds';
import { CARE_KIND_BY_ID } from '@/generated/careKinds';
import { kindIcon, kindStyle } from '@/ui/care/careKind';
import { kindNames, kindWords, type PeopleById } from '@/ui/care/careWords';
import { AppLink } from '@frameer/shell/AppLink';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { AddCareButton } from './AddCareButton';

const DAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri'];
const LONG = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday'];

interface Props {
  plan: CarePlan;
  /** The kids in household order; those without a usual week are left out. */
  kids: readonly Person[];
  people: PeopleById;
  helpers: readonly string[];
  /** An adult: an empty week offers Add care. */
  canEdit?: boolean;
}

function Piece({ kind, full, label, words, compact }: { kind: CareKindId; full: boolean; label: string; words: string; compact: boolean }) {
  return (
    <span role="img" aria-label={label} title={words} className={`flex h-[30px] items-center justify-center gap-1 rounded-[9px] text-[11.5px] font-semibold ${full ? 'col-span-2' : ''}`} style={kindStyle(kind)}>
      <LineIcon name={kindIcon(kind)} size={15} inherit />
      {full && !compact ? 'Full day' : null}
    </span>
  );
}

export function UsualWeek({ plan, kids, people, helpers, canEdit = false }: Props) {
  const [week, setWeek] = useState<'A' | 'B'>('A');
  // On a phone the pieces are too narrow for the words; the drawing and the label say it.
  const compact = useIsMobile();
  const usual = plan.usual[week];
  const ids = kids.map((k) => k.id).filter((id) => id in usual);
  const names = kindNames(people, helpers);
  const words = (kind: CareKindId) => kindWords(kind, names, 'label');
  return (
    <section aria-label="The usual week" data-testid="usual-week" id="usual-week" className="flex min-w-0 flex-col gap-2 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] px-4 py-3.5">
      <div className="flex items-center gap-2">
        <h3 className="flex-1 text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">The usual week</h3>
        {plan.weeks === 'ab' ? (
          <div role="group" aria-label="Weeks" className="inline-flex gap-0.5 rounded-xl bg-[var(--paper-3)] p-[3px]">
            {(['A', 'B'] as const).map((w) => (
              <button key={w} type="button" aria-pressed={week === w} onClick={() => setWeek(w)} className={`h-[26px] rounded-[9px] px-3 text-xs font-medium outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${week === w ? 'bg-[var(--paper)] text-[var(--ink)] shadow-[var(--shadow-pill)]' : 'text-[var(--ink-2)]'}`}>
                {`Week ${w}`}
              </button>
            ))}
          </div>
        ) : (
          <span className="text-xs text-[var(--ink-2)]">Every week</span>
        )}
      </div>
      <div className={compact ? 'hidden' : 'grid items-center gap-1.5'} style={{ gridTemplateColumns: '84px repeat(5, minmax(0, 1fr))' }} aria-hidden="true">
        <span />
        {DAYS.map((d) => (
          <span key={d} className="text-center text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">
            {d}
          </span>
        ))}
      </div>
      {ids.map((id) => {
        const child = people.get(id);
        const cells = usual[id] ?? [];
        return (
          <div
            key={id}
            role="group"
            aria-label={child?.name ?? id}
            className={compact ? 'flex flex-col gap-1.5 rounded-2xl border border-[var(--line)] p-3' : 'grid items-center gap-1.5'}
            style={compact ? undefined : { gridTemplateColumns: '84px repeat(5, minmax(0, 1fr))' }}
          >
            <span className="flex items-center gap-[7px] text-[13.5px] font-medium text-[var(--ink)]">
              {child ? <PersonAvatar initial={child.initial} hue={child.hue} size={22} /> : null}
              <span className="truncate">{child?.name}</span>
            </span>
            {DAYS.map((_, i) => {
              const cell = cells[i];
              const who = child?.name ?? '';
              if (!cell) return <span key={i} className={compact ? 'hidden' : undefined} />;
              // A half with no care (a day off, a morning at home) keeps its slot empty.
              const pieces =
                'full' in cell ? (
                  <span className="grid grid-cols-2 gap-[3px]">
                    <Piece compact={false} kind={cell.full} full label={`${who}, ${LONG[i]}: ${words(cell.full)}, full day`} words={CARE_KIND_BY_ID[cell.full].label} />
                  </span>
                ) : (
                  <span className="grid grid-cols-2 gap-[3px]">
                    {cell.am ? <Piece compact={compact} kind={cell.am} full={false} label={`${who}, ${LONG[i]} morning: ${words(cell.am)}`} words={words(cell.am)} /> : <span />}
                    {cell.pm ? <Piece compact={compact} kind={cell.pm} full={false} label={`${who}, ${LONG[i]} afternoon: ${words(cell.pm)}`} words={words(cell.pm)} /> : <span />}
                  </span>
                );
              // On a phone the days stack inside the child's card, each row with its weekday and room for the words.
              return compact ? (
                <div key={i} className="grid min-h-11 grid-cols-[44px_minmax(0,1fr)] items-center gap-2">
                  <span aria-hidden="true" className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">
                    {DAYS[i]}
                  </span>
                  {pieces}
                </div>
              ) : (
                <span key={i} className="contents">
                  {pieces}
                </span>
              );
            })}
          </div>
        );
      })}
      {kids.every((k) => !(k.id in plan.usual.A) && !(k.id in plan.usual.B)) ? (
        <div className="flex flex-col items-start gap-2 py-1" data-testid="usual-week-empty">
          {kids.length === 0 ? (
            <p className="text-[13px] text-[var(--ink)]">
              No children in the household yet. Add them under{' '}
              <AppLink href="/settings/people" className="text-[var(--coral-ink)] underline underline-offset-2">
                Settings › People
              </AppLink>
              , then plan their care here.
            </p>
          ) : (
            <p className="text-[13px] text-[var(--ink)]">No usual week yet. Add the care the children go to: a place, family who help or a parent, on the days it happens.</p>
          )}
          {kids.length > 0 && canEdit ? <AddCareButton /> : null}
        </div>
      ) : null}
      <p className="mt-0.5 text-[12.5px] leading-[1.45] text-[var(--ink-2)]">Morning and afternoon, each a half day. The plan fills every week of the school year; holidays, study days and closed days come from the places themselves.</p>
    </section>
  );
}
