/**
 * @file CareSeriesList.tsx
 * @description The care in the plan, one row per series: "Nina · De Berkhof · Mon to Thu, full days · from 1 Sep", drafts included. Adults get Edit (Add care's dialog, filled in) and Remove (stop from a date, or remove whole); anyone else sees the list without buttons.
 * Used by: the plan page.
 */
import { useState } from 'react';
import type { CarePlace, CarePlan } from '@/api/careTypes';
import type { Person } from '@/api/types';
import { CARE_KIND_BY_ID } from '@/generated/careKinds';
import { groupSeries, seriesWhen, seriesWhere, type CareSeries } from '@/lib/careSeries';
import { useCareIntentStore } from '@/stores/careIntentStore';
import { OUTLINE } from '@/ui/care/careClasses';
import { RemoveCareDialog } from './RemoveCareDialog';
import { useOpenCareForm } from './useCareForm';

interface Props {
  plan: CarePlan;
  places: readonly CarePlace[];
  people: ReadonlyMap<string, Person>;
  canEdit: boolean;
  today: string;
}

export function CareSeriesList({ plan, places, people, canEdit, today }: Props) {
  const openForm = useOpenCareForm();
  const [removing, setRemoving] = useState<{ series: CareSeries; title: string } | null>(null);
  const list = groupSeries(plan.rules ?? [], plan.drafts ?? []);
  const names = new Map([...people].map(([id, p]) => [id, p.name]));
  const line = (s: CareSeries): string => {
    const first = s.rules[0];
    const kind = first ? CARE_KIND_BY_ID[first.kind].label : '';
    return [people.get(s.child)?.name ?? '', seriesWhere(s, places, names, kind), seriesWhen(s)].join(' · ');
  };
  // The care item's menu asked to remove the care a rule belongs to (careIntentStore).
  const intent = useCareIntentStore((s) => s.intent);
  const askedRule = intent?.kind === 'remove' ? intent.rule : null;
  const asked = askedRule ? list.find((s) => s.rules.some((r) => r.id === askedRule)) : undefined;
  const shown = removing ?? (asked && canEdit ? { series: asked, title: line(asked) } : null);
  if (list.length === 0) return null;
  return (
    <section aria-label="Care in the plan" data-testid="care-series" className="flex min-w-0 flex-col gap-2 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] px-4 py-3.5">
      <h3 className="text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">Care in the plan</h3>
      <ul className="flex flex-col divide-y divide-[var(--line)]">
        {list.map((s) => (
          <li key={`${s.series}${s.draft}`} className="flex flex-wrap items-center gap-2 py-2">
            <span className="min-w-0 flex-1 text-[13.5px] text-[var(--ink)]">{line(s)}</span>
            {canEdit ? (
              <>
                <button type="button" aria-label={`Edit ${line(s)}`} onClick={() => openForm({ kind: 'add', seed: { edit: s } })} className={OUTLINE}>
                  Edit
                </button>
                <button type="button" aria-label={`Remove ${line(s)}`} onClick={() => setRemoving({ series: s, title: line(s) })} className={OUTLINE}>
                  Remove
                </button>
              </>
            ) : null}
          </li>
        ))}
      </ul>
      {shown ? (
        <RemoveCareDialog
          series={shown.series}
          title={shown.title}
          today={today}
          onClose={() => {
            setRemoving(null);
            useCareIntentStore.getState().clear();
          }}
        />
      ) : null}
    </section>
  );
}
