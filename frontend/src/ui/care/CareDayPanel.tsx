/**
 * @file CareDayPanel.tsx
 * @description The side panel of a block: the kind's picture, "Daycare, full day" with the place, day and hours, who drops off and who picks up (an open one with "Who?", as everywhere else), the group and its leader, and Swap this day. The details come from the day endpoint; until it answers the panel says so, and when it could not be loaded it says that with Try again (offline: not on this device yet). Adults can swap and call the child in sick (the sick sheet). No list of things to pack: Harbour keeps no lists.
 * Used by: CareDaySide (the calendar's side panel, when a care band is pressed) and Care's day panel (CareDayTabs).
 */
import { useEffect, useState } from 'react';
import { useCareIntentStore } from '@/stores/careIntentStore';
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';
import { CARE_KIND_BY_ID } from '@/generated/careKinds';
import type { BlockPanel, CareBlock, CareDayAnswer } from '@/api/careTypes';
import type { Person } from '@/api/types';
import { dayLabel } from '@/lib/calendarDates';
import { spanWord, type CareAxis } from '@/lib/careWeek';
import { SectionPicture, type PictureSection } from '@/pictures';
import { OUTLINE } from '@/ui/care/careClasses';
import { kindNames, kindWords, type PeopleById } from '@/ui/care/careWords';
import { LoadFailed } from '@/ui/LoadState';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { SwapForm } from './SwapForm';

interface Props {
  block: CareBlock;
  child: string;
  placeName: string;
  day: CareDayAnswer | null;
  /** The week's care days, for Swap this day. */
  days: readonly string[];
  people: readonly Person[];
  peopleById: PeopleById;
  axis: CareAxis;
  canEdit: boolean;
  /** Opens the sick sheet for the block's child and day; the page holds it, since the block is gone once the day is changed. */
  onSick: () => void;
  /** Opens Swap this day as a form of the page's side panel (Care). Without it the panel holds the swap itself, in a dialog (the calendar, whose panel shows this block). */
  onSwap?: () => void;
  /** The day could not be loaded (and none is held): the panel says so, with Try again calling `onRetry`. */
  failed?: boolean;
  onRetry?: () => void;
  /** More under the details: the calendar's links to the day's handoff events and to the plan. */
  children?: React.ReactNode;
}

function pictureOf(kind: CareBlock['kind']): PictureSection {
  const at = CARE_KIND_BY_ID[kind].at;
  return at === 'helpers' ? 'oma' : at === 'adult' ? 'family' : 'care';
}

function Row({ icon, label, children }: { icon: LineName; label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center gap-2.5 border-t border-[var(--line)] py-2 text-[13px]">
      <LineIcon name={icon} size={18} className="flex-shrink-0 text-[var(--coral-ink)]" />
      <span className="w-[62px] flex-shrink-0 text-[var(--ink-2)]">{label}</span>
      <span className="ml-auto flex min-w-0 items-center justify-end gap-1.5 text-right text-[var(--ink)]">{children}</span>
    </div>
  );
}

function Leg({ leg, people }: { leg: BlockPanel['drop']; people: PeopleById }) {
  if (!leg) return <span className="text-[var(--ink-2)]">None</span>;
  const by = leg.by ? people.get(leg.by) : undefined;
  return (
    <>
      {by ? <PersonAvatar initial={by.initial} hue={by.hue} size={18} /> : null}
      {by ? null : <span className="flex-shrink-0 rounded-full bg-[var(--paper-3)] px-1.5 text-[11px] font-semibold text-[var(--ink-2)]">Who?</span>}
      <span>{by ? `${by.name} ${leg.time}` : leg.time}</span>
    </>
  );
}

export function CareDayPanel({ block, child, placeName, day, days, people, peopleById, axis, canEdit, onSick, onSwap, failed = false, onRetry, children }: Props) {
  const [swapping, setSwapping] = useState(false);
  const date = block.key.slice(0, 10);
  // The care item's menu asked for Swap this day on this block (careIntentStore).
  const intent = useCareIntentStore((s) => s.intent);
  const asked = intent?.kind === 'swap' && intent.block === block.key;
  const closeSwap = () => {
    setSwapping(false);
    if (asked) useCareIntentStore.getState().clear();
  };
  const details = day?.panel[block.key];
  // With a page that holds the swap form, the menu's ask opens it there, once.
  useEffect(() => {
    if (asked && onSwap) {
      onSwap();
      useCareIntentStore.getState().clear();
    }
  }, [asked]); // eslint-disable-line react-hooks/exhaustive-deps -- once per ask
  const names = kindNames(peopleById, block.people);
  const words = block.label || kindWords(block.kind, names, 'label');
  const span = spanWord(block, axis).toLowerCase();
  const where = block.where || placeName || (CARE_KIND_BY_ID[block.kind].at === 'helpers' ? names.helpers : '');
  return (
    <div className="flex min-h-full flex-col gap-3 px-5 py-4" data-testid="care-panel">
      <div className="grid h-[104px] flex-none place-items-center rounded-[18px] bg-[var(--paper-2)]" aria-hidden="true">
        <SectionPicture section={pictureOf(block.kind)} size={96} width={pictureOf(block.kind) === 'care' ? 220 : 96} />
      </div>
      <div>
        <h2 className="text-[19px] font-[650] tracking-[-0.01em] text-[var(--ink)]">{`${words}, ${span}`}</h2>
        <p className="mt-0.5 text-[13px] text-[var(--ink-2)]">{[where, dayLabel(date), `${block.from} to ${block.to}`].filter(Boolean).join(' · ')}</p>
      </div>
      {details ? (
        <div className="flex flex-col">
          <Row icon="handoff" label="Drop-off">
            <Leg leg={details.drop} people={peopleById} />
          </Row>
          <Row icon="handoff" label="Pick-up">
            <Leg leg={details.pick} people={peopleById} />
          </Row>
          {details.group ? (
            <Row icon="contacts" label="Group">
              {[details.group, details.leader].filter(Boolean).join(' · ')}
            </Row>
          ) : null}
        </div>
      ) : failed && onRetry ? (
        <LoadFailed compact message="The day could not be loaded." offline="Not on this device yet. The day comes when you are back online." onRetry={onRetry} />
      ) : (
        <p role="status" className="text-[13px] text-[var(--ink-2)]">
          Loading the day…
        </p>
      )}
      {children}
      {canEdit ? (
        <div className="mt-auto flex gap-1.5 pt-2">
          <button type="button" onClick={() => (onSwap ? onSwap() : setSwapping(true))} className={`${OUTLINE} flex-1`}>
            <LineIcon name="swap" size={18} />
            Swap this day
          </button>
          <button type="button" onClick={onSick} className={`${OUTLINE} flex-1`}>
            <LineIcon name="sick" size={18} />
            Call in sick
          </button>
        </div>
      ) : null}
      {swapping || (asked && !onSwap) ? <SwapForm block={block} childName={child} date={date} days={days} people={people} onClose={closeSwap} /> : null}
    </div>
  );
}
