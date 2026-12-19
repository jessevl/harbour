/**
 * @file FreeBusy.tsx
 * @description Free and busy while an event is made or moved: for each person on it, a strip of the hours around it with their busy time (every calendar of theirs, the work calendar included, shown only as "Busy" where the viewer may not see titles) and the proposed time outlined, and in words "Free" or "Busy 09:00–10:30 · Busy". With Needs the car, the car joins the check: who else needs it then ("Mila also needs the car 08:30–10:00") or that it is free. Nothing is blocked. CarClashNote is the car's words alone, for the event panel, where it sits under the checkbox.
 * Used by: the event panel, the new-event panel and the drag popover.
 */
import { LineIcon } from '@frameer/icons/LineIcon';
import type { CalCollection, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { busyOn, carClashWords, overlapping, stretchWords, type CarUse, type Stretch } from '@/lib/freeBusy';
import { PersonAvatar } from '@/ui/PersonAvatar';

interface Props {
  day: string;
  /** The proposed time, in minutes after midnight of `day`. */
  from: number;
  to: number;
  /** Who the event is for. */
  who: readonly string[];
  people: readonly Person[];
  instances: readonly Instance[];
  collections: readonly CalCollection[];
  /** The key of the event being moved, which does not make its own people busy. */
  exclude?: string | null;
  /** The car's other users then, when the event needs the car; null leaves the car out. */
  carUses?: readonly CarUse[] | null;
  compact?: boolean;
}

const LABEL = 'text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]';

/** "Free", or "Busy 09:00–10:30 · Dentist, 11:00–12:00 · Busy". */
function busyWords(stretches: readonly Stretch[]): string {
  if (stretches.length === 0) return 'Free';
  return `Busy ${stretches.map((s) => `${stretchWords(s.from, s.to)}${s.label === 'Busy' ? ' · Busy' : ` · ${s.label}`}`).join(', ')}`;
}

/** The hours the strip shows: from 07:00 or an hour before, to 21:00 or an hour after, on whole hours. */
function stripHours(from: number, to: number): [number, number] {
  const start = Math.max(0, Math.min(7 * 60, Math.floor((from - 60) / 60) * 60));
  const end = Math.min(1440, Math.max(21 * 60, Math.ceil((to + 60) / 60) * 60));
  return [start, end];
}

function Strip({ stretches, from, to }: { stretches: readonly Stretch[]; from: number; to: number }) {
  const [start, end] = stripHours(from, to);
  const pct = (minutes: number) => `${((Math.min(end, Math.max(start, minutes)) - start) / (end - start)) * 100}%`;
  const width = (a: number, b: number) => `calc(${pct(b)} - ${pct(a)})`;
  return (
    <span aria-hidden="true" className="relative block h-2 w-full overflow-hidden rounded-full bg-[var(--paper-3)]">
      {stretches.map((s) => (
        <span key={s.key} className="absolute inset-y-0 bg-[var(--hue-gray-stroke)]" style={{ left: pct(s.from), width: width(s.from, s.to) }} />
      ))}
      <span className="absolute inset-y-0 rounded-full border-2 border-[var(--coral)]" style={{ left: pct(from), width: width(from, to) }} />
    </span>
  );
}

/** Who else needs the car, in words; nothing when nobody does. */
export function CarClashNote({ uses, people }: { uses: readonly CarUse[]; people: readonly Person[] }) {
  if (uses.length === 0) return null;
  return (
    <ul role="status" aria-label="The car" data-testid="car-clash-note" className="flex flex-col gap-1 rounded-[12px] bg-[var(--hue-red-fill)] px-3 py-2 text-[13px] text-[var(--hue-red-ink)]">
      {uses.map((use) => (
        <li key={use.key} className="flex items-center gap-1.5">
          <LineIcon name="car" size={14} inherit />
          {carClashWords(use, people)}
        </li>
      ))}
    </ul>
  );
}

export function FreeBusy({ day, from, to, who, people, instances, collections, exclude = null, carUses = null, compact = false }: Props) {
  const rows = who.flatMap((id) => {
    const person = people.find((p) => p.id === id);
    if (!person) return [];
    const stretches = busyOn(instances, collections, id, day, exclude);
    return [{ person, stretches, then: overlapping(stretches, from, to) }];
  });
  if (rows.length === 0 && carUses === null) return null;
  return (
    <section aria-label="Free and busy" data-testid="free-busy" className="flex flex-col gap-1.5">
      {compact ? null : <span className={LABEL}>Free and busy</span>}
      {rows.length > 0 ? (
        <ul className="flex flex-col gap-1.5">
          {rows.map(({ person, stretches, then }) => (
            <li key={person.id} data-person={person.id} className="flex flex-col gap-1">
              <span className="flex min-w-0 items-center gap-1.5 text-[13px] text-[var(--ink)]">
                <PersonAvatar initial={person.initial} hue={person.hue} size={18} />
                <span className="font-medium">{person.name}</span>
                <span className={`min-w-0 truncate ${then.length > 0 ? 'font-medium' : 'text-[var(--ink-2)]'}`} data-testid="busy-words">
                  {busyWords(then)}
                </span>
              </span>
              <Strip stretches={stretches} from={from} to={to} />
            </li>
          ))}
        </ul>
      ) : null}
      {carUses === null ? null : carUses.length > 0 ? <CarClashNote uses={carUses} people={people} /> : <p className="text-[13px] text-[var(--ink-2)]">The car is free then.</p>}
    </section>
  );
}
