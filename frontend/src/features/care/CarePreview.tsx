/**
 * @file CarePreview.tsx
 * @description Add care's live preview: the child's first week from the start date with the new half days ringed, then what saving does in a list: "No clashes" (or what overlaps), "Oma picks up both days · asked on save". The numbers and the blocks are the server's (`/api/care/preview`, asked 200 ms after the last change); until the first answer the week shows only what is there.
 * Used by: Add care.
 */
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';
import type { PreviewAnswer } from '@/api/careTypes';
import { CARE_KIND_BY_ID } from '@/generated/careKinds';
import { addDays, dayLabel } from '@/lib/calendarDates';
import { DEFAULT_AXIS, yOf } from '@/lib/careWeek';
import { hueVar } from '@/lib/hue';
import { kindIcon } from '@/ui/care/careKind';
import { joinNames, shortName, type PeopleById } from '@/ui/care/careWords';

const HEIGHT = 150;
const LETTERS = ['M', 'T', 'W', 'T', 'F'];
const DAYS = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday'];

function LineLine({ icon, tone, note, children }: { icon: LineName; tone?: 'good' | 'warn'; note?: string; children: string }) {
  const color = tone === 'good' ? 'text-[var(--hue-green-ink)]' : tone === 'warn' ? 'text-[var(--hue-orange-ink)]' : 'text-[var(--ink-2)]';
  return (
    <li className="flex items-center gap-2.5 px-3.5 py-2.5 text-[13px] text-[var(--ink)]">
      <LineIcon name={icon} size={16} className={color} />
      <span className="flex-1">{children}</span>
      {note ? <span className="text-xs text-[var(--ink-2)]">{note}</span> : null}
    </li>
  );
}

interface Props {
  preview: PreviewAnswer | null;
  pending: boolean;
  failure: string;
  people: PeopleById;
}

function askWords(ask: PreviewAnswer['asks'][number], people: PeopleById): string {
  const who = joinNames(ask.to.map((id) => shortName(people.get(id)?.name ?? 'Someone')));
  const verb = ask.handoff === 'pick' ? 'picks up' : 'drops off';
  const days = ask.weekdays.length === 2 ? 'both days' : ask.weekdays.length === 1 ? `on ${DAYS[(ask.weekdays[0] ?? 1) - 1] ?? 'the day'}s` : 'all days';
  return `${who} ${verb} ${days}`;
}

export function CarePreview({ preview, pending, failure, people }: Props) {
  const week = preview?.week ?? '';
  return (
    <div className="flex flex-col gap-3" data-testid="care-preview" aria-busy={pending}>
      <div className="grid grid-cols-5 gap-1" role="img" aria-label={week ? `The week of ${dayLabel(week)} with the new half days ringed` : 'The week, once half days are chosen'}>
        {LETTERS.map((letter, i) => (
          <div key={i} className="flex flex-col gap-1">
            <span aria-hidden="true" className="text-center text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">
              {letter}
            </span>
            <div className="relative overflow-hidden rounded-[10px] bg-[var(--paper-2)]" style={{ height: HEIGHT }}>
              {(preview?.blocks ?? [])
                .filter((b) => week !== '' && b.date === addDays(week, i))
                .map((b) => {
                  const hue = CARE_KIND_BY_ID[b.kind].hue;
                  const top = yOf(b.from, DEFAULT_AXIS, HEIGHT);
                  const bottom = yOf(b.to, DEFAULT_AXIS, HEIGHT);
                  return (
                    <div
                      key={`${b.date}${b.from}${b.kind}`}
                      className="absolute inset-x-[3px] grid place-items-center rounded-lg"
                      style={{ top: top + 1, height: Math.max(bottom - top - 3, 8), background: hueVar(hue, 'fill'), color: hueVar(hue, 'ink'), ...(b.new ? { boxShadow: '0 0 0 2px var(--coral-line)' } : {}) }}
                    >
                      <LineIcon name={kindIcon(b.kind)} size={15} inherit />
                    </div>
                  );
                })}
            </div>
          </div>
        ))}
      </div>
      <ul className="flex flex-col divide-y divide-[var(--line)] rounded-2xl bg-[var(--paper)] shadow-[inset_0_0_0_1px_var(--line)]" aria-live="polite">
        {failure ? (
          <LineLine icon="checkin" tone="warn">
            {failure}
          </LineLine>
        ) : null}
        {preview && preview.clashes.length === 0 ? (
          <LineLine icon="checkin" tone="good">
            No clashes
          </LineLine>
        ) : null}
        {preview && preview.clashes.length > 0 ? (
          <LineLine icon="closed" tone="warn">
            {`Overlaps other care on ${joinNames([...new Set(preview.clashes.map((c) => dayLabel(c.date)))])}`}
          </LineLine>
        ) : null}
        {(preview?.asks ?? []).map((ask, i) => (
          <LineLine key={i} icon="armchair" note="asked on save">
            {askWords(ask, people)}
          </LineLine>
        ))}
      </ul>
    </div>
  );
}
