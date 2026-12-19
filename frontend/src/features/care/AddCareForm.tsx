/**
 * @file AddCareForm.tsx
 * @description Add care: one form to say who is cared for, by what kind of care and where, on which half days, how often and with which handoffs. Beside the fields in a dialog, below them in the 480 px side panel, the live preview of the child's week with the new half days ringed ("No clashes", "Oma picks up both days · asked on save"); the server is asked 200 ms after the last change. "Add to Pip's plan" saves the rules and asks a helper who takes a new leg; "Save as a draft" keeps them in the plan only. Opened with a child, place and first day from a care page, or empty.
 * It also edits a series of the plan (the seed's `edit`): the same fields filled in, "Change from" (past days never change; a draft or a series that has not started is changed in place), the preview before saving (the series' own rules are not counted as clashes), "Save changes".
 * Used by: the care layout's form host (the side panel on desktop, a sheet on a phone), opened through the care form store.
 */
import { useEffect, useMemo, useState } from 'react';
import { useIsMobile } from '@frameer/shell/useShellMode';
import { conflictOf, getPlan } from '@/api/careApi';
import type { CareAsk, CarePlan, CareSettings } from '@/api/careTypes';
import { CARE_KIND_BY_ID, type CareKindId } from '@/generated/careKinds';
import { choicesFromSeries, isWhole, nextRunDay } from '@/lib/careSeries';
import { atOurHome, handoffsFor, readyToPreview, rulesFromChoices, type AddCareChoices, type HandoffChoice } from '@/lib/addCare';
import { addDays, dayLabel, nowIn, weekStart } from '@/lib/calendarDates';
import { halvesSummary, pickedWeekdays, takenFromPlan, type Pick, type Taken } from '@/lib/halfDays';
import { SectionPicture } from '@/pictures';
import { useAuthStore } from '@/stores/authStore';
import { RefusedGroup } from '@/ui/care/RefusedGroup';
import { useRefusedField } from '@/ui/useRefusedField';
import { useCareStore } from '@/stores/careStore';
import { useHouseholdStore } from '@/stores/householdStore';
import type { AddCareSeed } from '@/stores/careFormStore';
import { CareFormFrame, type FormHost } from '@/ui/care/CareFormFrame';
import { PRIMARY, QUIET } from '@/ui/care/careClasses';
import { joinNames, kindNames, kindWords, peopleById, shortName } from '@/ui/care/careWords';
import { Handoffs, HowOften, Kids, Kinds, Label, Where, type Repeat } from './AddCareFields';
import { CarePreview } from './CarePreview';
import { HalfDayGrid } from './HalfDayGrid';
import { usePreview } from './usePreview';

const FALLBACK_DAY: CareSettings['day'] = { start: '08:00', midday: '12:30', end: '18:00', weekdays: [1, 2, 3, 4, 5] };

/** What a refused field of the rules means, in the form's words (the server's names and text never show). */
const RULE_FIELDS: Readonly<Record<string, string>> = {
  rules: 'Choose at least one morning or afternoon.',
  child: 'Choose a child of the household.',
  children: 'Choose a child of the household.',
  place: 'Choose a place for this care.',
  times: 'The start must be before the end.',
  by: 'Choose an adult or family who help for the drop-off and pick-up.',
  helpers: 'Choose a contact from the Family book.',
  date: 'Choose the first day.',
  fromDate: 'Choose the day the change starts.',
  weekday: 'Choose the weekdays and the first day.',
};

const weekdayOf = (date: string): number => ((new Date(`${date}T12:00:00Z`).getUTCDay() + 6) % 7) + 1;

export function AddCareForm({ seed, onClose: close, host }: { seed: AddCareSeed; onClose: () => void; host?: FormHost }) {
  const isMobile = useIsMobile();
  const stacked = host === 'panel' && !isMobile;
  const household = useHouseholdStore((s) => s.household);
  const me = useAuthStore((s) => s.me?.id ?? '');
  const places = useCareStore((s) => s.places);
  const careDay = useCareStore((s) => s.careDay) ?? FALLBACK_DAY;
  const people = household?.people;
  const index = useMemo(() => peopleById(people ?? []), [people]);
  const kids = useMemo(() => (people ?? []).filter((p) => p.role === 'kid'), [people]);
  const helpers = useMemo(() => (people ?? []).filter((p) => p.role === 'contact'), [people]);
  const adults = useMemo(() => (people ?? []).filter((p) => p.role === 'adult'), [people]);
  const today = nowIn(household?.timeZone ?? 'Europe/Amsterdam').date;

  const series = seed.edit;
  const whole = series ? isWhole(series, today) : false;
  const [initial] = useState(() => (series ? choicesFromSeries(series, whole ? (series.rules[0]?.start ?? today) : nextRunDay(series, today)) : null));
  const [choices, setChoices] = useState<AddCareChoices>(() => {
    if (initial) return initial.choices;
    const seeded = places.find((p) => p.id === seed.place);
    const kind: CareKindId = seeded?.kind ?? (places.some((p) => p.kind === 'pre') ? 'pre' : 'day');
    const youngest = [...kids].sort((a, b) => b.birthDate.localeCompare(a.birthDate))[0]?.id ?? '';
    return { child: seed.child ?? youngest, kind, place: seeded?.id ?? places.find((p) => p.kind === kind)?.id ?? '', people: [], picks: [], weeks: 'every', start: seed.start ?? addDays(weekStart(today), 7), end: '', termOnly: true, handoffs: {} };
  });
  const [repeat, setRepeat] = useState<Repeat>(initial && initial.choices.weeks !== 'every' ? 'ab' : 'every');
  const [changes, setChanges] = useState<Record<number, Partial<HandoffChoice>>>(initial?.changes ?? {});
  const [plan, setPlan] = useState<CarePlan | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  // Handoffs are not shown for care at our home: a refusal of theirs is said in the form's line instead of marking nothing.
  const refused = useRefusedField(atOurHome(choices.kind) ? Object.fromEntries(Object.entries(RULE_FIELDS).filter(([name]) => name !== 'by' && name !== 'times')) : RULE_FIELDS, { words: RULE_FIELDS });
  const [done, setDone] = useState<{ draft: boolean; asks: CareAsk[] } | null>(null);

  useEffect(() => {
    void useCareStore.getState().loadCareDay();
  }, []);

  // What the plan holds for the children as of the first day, for the grid and the handoffs' defaults.
  useEffect(() => {
    let live = true;
    void getPlan(choices.start)
      .then((p) => live && setPlan(p))
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [choices.start]);

  const at = CARE_KIND_BY_ID[choices.kind].at;
  const helperIds = helpers.map((h) => h.id);
  const placeId = at === 'place' && !places.some((p) => p.id === choices.place && p.kind === choices.kind) ? (places.find((p) => p.kind === choices.kind)?.id ?? '') : choices.place;
  const peopleIds = at === 'helpers' ? (choices.people.length > 0 ? choices.people : helperIds) : at === 'adult' ? (choices.people.length > 0 ? choices.people : [me || (adults[0]?.id ?? '')]) : [];
  const once = repeat === 'once';
  const picks = once ? choices.picks.filter((p) => p.weekday === weekdayOf(choices.start)) : choices.picks;
  const place = places.find((p) => p.id === placeId);
  const handoffs = handoffsFor(picks, place, careDay, plan, choices.child, me, changes);
  const effective: AddCareChoices = { ...choices, place: placeId, people: peopleIds, picks, handoffs, weeks: repeat === 'ab' ? (choices.weeks === 'B' ? 'B' : 'A') : 'every', end: once ? choices.start : choices.end };
  const rules = rulesFromChoices(effective, places, careDay);
  const ready = readyToPreview(effective);
  const { preview, failure, pending } = usePreview(JSON.stringify(rules), ready, series && !series.draft ? { series: series.series, fromDate: choices.start } : undefined);
  const shown = ready ? preview : null;
  // Editing: the server leaves the series out of the plan it previews against, so its own rules are not clashes.
  const clashes = (shown?.clashes.length ?? 0) > 0;

  const taken = useMemo<Taken>(() => {
    const all = takenFromPlan(plan, choices.child);
    if (!series) return all;
    // Editing: the halves the series holds today are its own, not another care's.
    return all.map((cell, i) => {
      const mine = series.rules.find((r) => r.weekday === i + 1)?.halves ?? [];
      return { am: mine.includes('am') ? null : cell.am, pm: mine.includes('pm') ? null : cell.pm };
    });
  }, [plan, choices.child, series]);
  const name = index.get(choices.child)?.name ?? 'the child';
  const kindLabel = (kind: CareKindId) => kindWords(kind, kindNames(index, helperIds), 'label');
  const patch = (next: Partial<AddCareChoices>) => setChoices((c) => ({ ...c, ...next }));

  const save = async (draft: boolean) => {
    setBusy(true);
    setError('');
    try {
      const from = whole ? '' : choices.start;
      const asks = series ? await useCareStore.getState().changeSeries(series, rules, from) : await useCareStore.getState().addRules(rules, draft);
      setDone({ draft: series ? series.draft : draft, asks });
    } catch (failed) {
      setError(conflictOf(failed)?.clashes.length ? 'This care overlaps other care of the child on some of these days. Change the days or the times.' : (refused.fail(failed, 'Could not save the care.') ?? ''));
    } finally {
      setBusy(false);
    }
  };

  const askedNames = done ? joinNames([...new Set(done.asks.flatMap((a) => a.to))].map((id) => shortName(index.get(id)?.name ?? ''))) : '';
  const summary = halvesSummary(shown?.halvesPerWeek ?? picks.length, shown?.minutesPerWeek ?? 0);

  return (
    <CareFormFrame onClose={close} title={series ? 'Edit care' : 'Add care'} size="4xl" host={host}>
      <div className="flex flex-col gap-3" data-testid="add-care">
        {done ? (
          <div role="status" className="flex flex-col gap-3 py-2" data-testid="add-care-done">
            <p className="text-[15px] text-[var(--ink)]">{series ? `Changed ${name}’s plan${whole ? '' : ` from ${dayLabel(choices.start)}`}.` : done.draft ? `Saved as a draft in ${name}’s plan.` : `Added to ${name}’s plan.`}</p>
            {done.asks.length > 0 ? <p className="text-[14px] text-[var(--ink-2)]">{`Asked ${askedNames}. They answer in the app or by mail.`}</p> : null}
            <div className="flex justify-end">
              <button type="button" onClick={close} className={PRIMARY}>
                Done
              </button>
            </div>
          </div>
        ) : (
          <div className={stacked ? 'flex flex-col gap-5' : 'grid gap-5 md:max-h-[calc(100dvh-150px)] md:grid-cols-[minmax(0,1fr)_300px] md:grid-rows-[minmax(0,1fr)]'}>
            <div className={`flex min-w-0 flex-col gap-3.5 ${stacked ? '' : 'md:min-h-0 md:overflow-y-auto md:pr-2'}`}>
              <Label>For</Label>
              <RefusedGroup refused={refused} names={['child', 'children']} label="For">{series ? <p className="text-[15px] font-medium text-[var(--ink)]">{name}</p> : <Kids kids={kids} value={choices.child} onChange={(child) => patch({ child, picks: [] })} />}</RefusedGroup>
              <Label>What kind</Label>
              <Kinds value={choices.kind} onChange={(kind) => patch({ kind, place: places.find((p) => p.kind === kind)?.id ?? '', people: [], picks: choices.picks.filter((pick) => !taken[pick.weekday - 1]?.[pick.half]) })} words={kindLabel} />
              <Label>Where</Label>
              <RefusedGroup refused={refused} names={['place', 'helpers']} label="Where">
              <Where kind={choices.kind} place={placeId} people={peopleIds} places={places} helpers={helpers} adults={adults} onPlace={(id) => patch({ place: id })} onPeople={(ids) => patch({ people: ids })} />
              </RefusedGroup>
              <Label right={summary}>Which half days</Label>
              <RefusedGroup refused={refused} names={['rules']} label="Half-day rules">
              <HalfDayGrid taken={taken} picks={picks} kind={choices.kind} takenWords={(k) => kindWords(k, kindNames(index, helperIds), 'short')} onChange={(next: Pick[]) => patch({ picks: next })} />
              </RefusedGroup>
              <Label>How often</Label>
              <RefusedGroup refused={refused} names={['date', 'fromDate', 'weekday']} label="How often">
              <HowOften repeat={repeat} start={choices.start} end={choices.end} termOnly={choices.termOnly} onRepeat={setRepeat} onStart={(start) => patch({ start })} onEnd={(end) => patch({ end })} onTerm={(termOnly) => patch({ termOnly })} changing={series !== undefined && !whole} />
              </RefusedGroup>
              {series && !whole ? <p className="text-[12.5px] text-[var(--ink-2)]">Days before this date stay as they were.</p> : null}
              {atOurHome(choices.kind) ? null : (
                <>
                  <Label>Handoffs, unless the week says otherwise</Label>
                  <RefusedGroup refused={refused} names={['by', 'times']} label="Handoffs">
                  <Handoffs weekdays={pickedWeekdays(picks)} handoffs={handoffs} options={[...adults, ...helpers]} onChange={(weekday, change) => setChanges((all) => ({ ...all, [weekday]: { ...all[weekday], ...change } }))} />
                  </RefusedGroup>
                </>
              )}
            </div>
            <aside className={`flex min-w-0 flex-col gap-3 rounded-2xl bg-[var(--paper-2)] p-4 ${stacked ? '' : 'md:min-h-0 md:overflow-y-auto'}`} aria-label="Preview">
              <div aria-hidden="true" className="grid h-[100px] place-items-center rounded-2xl bg-[var(--paper)]">
                <SectionPicture section="care" size={90} width={120} />
              </div>
              <div>
                <h3 className="text-base font-[650] text-[var(--ink)]">{`${name}’s week from ${new Date(`${choices.start}T12:00:00Z`).toLocaleDateString('en-GB', { month: 'long', timeZone: 'UTC' })}`}</h3>
                <p className="text-[12.5px] text-[var(--ink-2)]">New half days ringed</p>
              </div>
              <CarePreview preview={shown} pending={pending} failure={failure} people={index} />
              {error ? (
                <p role="alert" className="text-[13px] text-[var(--ink)]">
                  {error}
                </p>
              ) : null}
              <div className="mt-auto flex flex-col gap-1">
                <button type="button" disabled={busy || pending || !ready || clashes} onClick={() => void save(false)} className={`${PRIMARY} h-11 w-full`}>
                  {series ? 'Save changes' : `Add to ${name}’s plan`}
                </button>
                {series ? null : (
                  <button type="button" disabled={busy || pending || !ready} onClick={() => void save(true)} className={`${QUIET} w-full`}>
                    Save as a draft
                  </button>
                )}
              </div>
            </aside>
          </div>
        )}
      </div>
    </CareFormFrame>
  );
}
