/**
 * @file PlaceCard.tsx
 * @description One place of the plan: its kind's drawing, name and kind, the children who go there (avatars), then its facts in rows: hours, where its closed days come from, who collects, the group and leader, the pick-up note and extra days (the mail address is in the editor and on the Ask mail). At the foot, the next closed stretch as a tag, and for a place that offers extra days a mail to ask for one. Adults change the place in the editor.
 * Used by: the plan page.
 */
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';
import type { CarePlace, PlanPlace } from '@/api/careTypes';
import { CARE_KIND_BY_ID } from '@/generated/careKinds';
import { closedSourceWords, hoursWords, nextClosedWords } from '@/lib/carePlaces';
import { CareDot } from '@/ui/care/CareDot';
import { OUTLINE } from '@/ui/care/careClasses';
import { PersonAvatar } from '@/ui/PersonAvatar';
import { mailtoHref } from '@/lib/contactLinks';
import type { PeopleById } from '@/ui/care/careWords';

interface Props {
  place: CarePlace;
  /** The plan's entry for the place: its next closed stretch. */
  entry: PlanPlace | undefined;
  people: PeopleById;
  placeNames: ReadonlyMap<string, string>;
  canEdit: boolean;
  onEdit: () => void;
}

function Row({ icon, label, children }: { icon: LineName; label: string; children: React.ReactNode }) {
  return (
    <div className="flex items-start gap-2 border-t border-[var(--line)] py-[7px] text-[13px] leading-[1.4]">
      <LineIcon name={icon} size={16} className="mt-px flex-shrink-0 text-[var(--coral)]" />
      <span className="w-[62px] flex-shrink-0 text-[var(--ink-2)]">{label}</span>
      <span className="min-w-0 break-words text-[var(--ink)]">{children}</span>
    </div>
  );
}

export function PlaceCard({ place, entry, people, placeNames, canEdit, onEdit }: Props) {
  const next = nextClosedWords(entry?.nextClosed ?? place.nextClosed);
  return (
    <section aria-label={place.name} data-testid={`place-${place.id}`} id={`place-${place.id}`} className="flex min-w-0 flex-col gap-2 rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] px-4 py-3.5">
      <div className="flex items-center gap-2.5">
        <CareDot kind={place.kind} size={34} />
        <div className="min-w-0 flex-1">
          <h3 className="break-words text-[15px] font-[650] leading-tight text-[var(--ink)]">{place.name}</h3>
          <p className="flex items-center gap-1.5 text-xs text-[var(--ink-2)]">
            {CARE_KIND_BY_ID[place.kind].label}
            <span aria-hidden="true" className="inline-flex -space-x-1.5">
              {place.children.map((id) => {
                const child = people.get(id);
                return child ? <PersonAvatar key={id} initial={child.initial} hue={child.hue} size={18} /> : null;
              })}
            </span>
          </p>
        </div>
        {canEdit ? (
          <button type="button" onClick={onEdit} aria-label={`Change ${place.name}`} className="flex h-8 w-8 max-md:h-11 max-md:w-11 flex-shrink-0 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] hover:text-[var(--ink)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
            <LineIcon name="rename" size={16} />
          </button>
        ) : null}
      </div>
      <div>
        <Row icon="hours" label="Hours">
          {hoursWords(place.hours)}
        </Row>
        <Row icon="calendar" label="Closed">
          {closedSourceWords(place, placeNames)}
        </Row>
        {place.collectsFrom ? (
          <Row icon="handoff" label="Collects">
            {`Picks up at ${placeNames.get(place.collectsFrom) ?? 'another place'}`}
          </Row>
        ) : null}
        {place.site ? (
          <Row icon="places" label="Sits in">
            {placeNames.get(place.site) ?? 'another place'}
          </Row>
        ) : null}
        {place.group || place.leader ? (
          <Row icon="contacts" label="Group">
            {[place.group, place.leader].filter(Boolean).join(' · ')}
          </Row>
        ) : null}
        {place.pickupNote ? (
          <Row icon="school" label="Pick-up">
            {place.pickupNote}
          </Row>
        ) : null}
        {place.extraDays ? (
          <Row icon="sun" label="Extra days">
            {[`${place.extraDays.from}–${place.extraDays.to}`, place.extraDays.price].filter(Boolean).join(' · ')}
          </Row>
        ) : null}
      </div>
      <div className="mt-auto flex flex-col gap-1.5 pt-1">
        {next ? (
          <span className="inline-flex items-center gap-1.5 self-start rounded-full bg-[var(--paper-3)] px-2.5 py-1 text-xs text-[var(--ink)]">
            <LineIcon name="closed" size={13} />
            {next}
          </span>
        ) : null}
        {canEdit && place.extraDays && place.mail ? (
          <a href={mailtoHref(place.mail, 'An extra day?')} className={`${OUTLINE} h-8 max-md:h-11 self-start`}>
            {`Ask ${place.name}`}
          </a>
        ) : null}
      </div>
    </section>
  );
}
