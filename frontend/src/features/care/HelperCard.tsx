/**
 * @file HelperCard.tsx
 * @description Family who help (the plan's contacts; the engine calls them helpers): Oma and Opa with their cottage, the days they usually have the children (at ours or at theirs, from when, which children), and when they are next away. Away days, theirs and the adults', are added and removed on the Away card below it. Family who help never sign in: Harbour mails them the asks. A plan without them says how they are added (Add care, from the Family book) instead of an empty card.
 * Used by: the plan page.
 */
import { LineIcon } from '@frameer/icons/LineIcon';
import type { CarePlan } from '@/api/careTypes';
import type { Person } from '@/api/types';
import { awayWords, helperDayWords } from '@/lib/carePlaces';
import { SectionPicture } from '@/pictures';
import { CareDot } from '@/ui/care/CareDot';
import type { PeopleById } from '@/ui/care/careWords';
import { joinNames } from '@/ui/care/careWords';
import { PersonAvatar } from '@/ui/PersonAvatar';

interface Props {
  plan: CarePlan;
  helpers: readonly Person[];
  people: PeopleById;
}

function Stack({ people, size }: { people: readonly Person[]; size: number }) {
  return (
    <span aria-hidden="true" className="inline-flex flex-shrink-0 -space-x-1.5">
      {people.map((p) => (
        <PersonAvatar key={p.id} initial={p.initial} hue={p.hue} size={size} />
      ))}
    </span>
  );
}

export function HelperCard({ plan, helpers, people }: Props) {
  const title = joinNames(helpers.map((h) => h.name));
  const away = plan.nextAway ? awayWords(plan.nextAway) : null;
  return (
    <section aria-label={title || 'Family who help'} data-testid="helper-card" id="helpers" className="flex min-w-0 flex-col gap-2 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] px-4 py-3.5">
      <div className="flex items-center gap-2.5">
        <span aria-hidden="true" className="flex-none">
          <SectionPicture section="oma" size={52} width={64} />
        </span>
        <div className="min-w-0 flex-1">
          <h3 className="text-[15px] font-[650] text-[var(--ink)]">{title || 'Family who help'}</h3>
          {title ? <p className="text-xs text-[var(--ink-2)]">Family who help</p> : null}
        </div>
        <Stack people={helpers} size={24} />
      </div>
      {helpers.length === 0 ? (
        <p className="text-[13px] text-[var(--ink)]" data-testid="helpers-empty">
          No family who help yet. Grandparents or a sitter from the Family book are added with Add care, as care at ours or at theirs.
        </p>
      ) : (
        <ul aria-label="Usual days" className="overflow-hidden rounded-[var(--radius-list)] border border-[var(--line)]">
          {plan.helperDays.map((day) => (
            <li key={`${day.weekday}-${day.kind}`} className="flex min-h-11 items-center gap-2.5 border-b border-[var(--line)] px-3 py-1.5 last:border-b-0">
              <CareDot kind={day.kind} size={24} />
              <span className="flex-1 text-[13px] text-[var(--ink)]">{helperDayWords(day)}</span>
              <Stack people={day.children.map((id) => people.get(id)).filter((p): p is Person => p !== undefined)} size={18} />
            </li>
          ))}
          {plan.helperDays.length === 0 ? <li className="px-3 py-3 text-[13px] text-[var(--ink-2)]">No usual days in the plan.</li> : null}
        </ul>
      )}
      {away ? (
        <div className="flex items-center gap-2 rounded-[13px] bg-[var(--paper-2)] px-3 py-2 text-[13px] text-[var(--ink)]" data-testid="next-away">
          <LineIcon name="sun" size={16} className="text-[var(--ink-2)]" />
          <span className="flex-1">{away}</span>
        </div>
      ) : null}
    </section>
  );
}
