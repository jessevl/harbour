/**
 * @file FindTime.tsx
 * @description Find a time: a button next to Free and busy in the event panels that opens the stretches in which the people on the event are all free, from the server's slot engine (08:00 to 20:00 every day, "Workdays only" to skip the weekend). The people start as the event's For and can be changed, the length is 30 minutes to 3 hours, the window 7 or 14 days from the event's day (never the past). The stretches come by day; choosing one sets the event's day and times to the start of the stretch for the chosen length. Busy time is the viewer's own view of it, so a work calendar shows no more than it does elsewhere.
 * Used by: the event panel and the new-event panel.
 */
import { useEffect, useState } from "react";
import { Select } from "@frameer/components";
import Toggle from "@frameer/components/ui/Toggle";
import { getFreeSlots, type FreeSlot } from "@/api/calendarApi";
import type { Person } from "@/api/types";
import {
  clock,
  dayOf,
  longDayLabel,
  minutesOf,
  nowIn,
} from "@/lib/calendarDates";
import { LABEL } from "@/ui/fields";
import { PersonToggles } from "@/ui/PersonChip";

interface Props {
  /** The event's day: the search starts there, or today when that has passed. */
  day: string;
  /** Who the event is for: the people to start with. */
  who: readonly string[];
  people: readonly Person[];
  tz: string;
  /** The length to look for, in minutes, from the event's own times. */
  minutes: number;
  /** A stretch was chosen: the day and the start and end, in minutes after midnight. */
  onPick: (day: string, from: number, to: number) => void;
}

const LENGTHS = [30, 60, 90, 120, 180].map((value) => ({
  value: String(value),
  label:
    value < 60
      ? `${value} min`
      : value % 60 === 0
        ? `${value / 60} h`
        : `${Math.floor(value / 60)} h ${value % 60}`,
}));
const FOCUS =
  "outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]";

/** The length in the list nearest to the event's own. */
function nearestLength(minutes: number): number {
  return Number(
    LENGTHS.reduce((best, l) =>
      Math.abs(Number(l.value) - minutes) <
      Math.abs(Number(best.value) - minutes)
        ? l
        : best,
    ).value,
  );
}

export function FindTime({ day, who, people, tz, minutes, onPick }: Props) {
  const [open, setOpen] = useState(false);
  const [chosen, setChosen] = useState<readonly string[]>(who);
  const [length, setLength] = useState(() => nearestLength(minutes));
  const [days, setDays] = useState<7 | 14>(7);
  const [workdays, setWorkdays] = useState(false);
  // The last answer with the question it answered, so a changed question reads as "Looking…" without a state change in the effect.
  const [answer, setAnswer] = useState<{
    question: string;
    slots: FreeSlot[] | null;
  } | null>(null);
  const today = nowIn(tz).date;
  const from = day < today ? today : day;
  const question = JSON.stringify([from, days, length, chosen, workdays]);

  useEffect(() => {
    if (!open) return undefined;
    let live = true;
    getFreeSlots({
      from,
      days,
      minutes: length,
      people: chosen,
      workdays,
    }).then(
      (found) => live && setAnswer({ question, slots: found }),
      () => live && setAnswer({ question, slots: null }),
    );
    return () => {
      live = false;
    };
    // `question` stands for the inputs it was made from.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open, question]);
  const current = answer?.question === question ? answer : null;
  const slots = current?.slots ?? null;
  const failed = current !== null && current.slots === null;

  const byDay = new Map<string, FreeSlot[]>();
  for (const slot of slots ?? [])
    byDay.set(dayOf(slot.start), [
      ...(byDay.get(dayOf(slot.start)) ?? []),
      slot,
    ]);

  return (
    <div className="flex flex-col gap-3" data-testid="find-time">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => {
          // The event's For may have changed since this mounted; opening starts from everyone it is for now.
          if (!open) setChosen(who);
          setOpen(!open);
        }}
        className={`inline-flex h-[30px] items-center self-start rounded-full border-[1.5px] border-dashed border-[var(--line-2)] px-3 text-[13px] font-medium text-[var(--ink)] hover:bg-[var(--hover)] ${FOCUS}`}
      >
        Find a time
      </button>
      {open ? (
        <section
          aria-label="Find a time"
          className="flex flex-col gap-3 rounded-[14px] bg-[var(--paper-3)] p-3"
        >
          <div className="flex flex-col gap-1.5">
            <span className={LABEL}>Who must be free</span>
            <PersonToggles
              people={people}
              selected={chosen}
              label="Who must be free"
              onToggle={(id) =>
                setChosen(
                  chosen.includes(id)
                    ? chosen.filter((p) => p !== id)
                    : [...chosen, id],
                )
              }
            />
          </div>
          <div className="flex flex-wrap items-end gap-3">
            <div className="flex flex-col gap-1.5">
              <span className={LABEL}>Length</span>
              <Select
                value={String(length)}
                onChange={(value) => setLength(Number(value))}
                options={LENGTHS}
              />
            </div>
            <div
              role="group"
              aria-label="Look ahead"
              className="inline-flex rounded-xl bg-[var(--paper)] p-[3px]"
            >
              {([7, 14] as const).map((n) => (
                <button
                  key={n}
                  type="button"
                  aria-pressed={days === n}
                  onClick={() => setDays(n)}
                  className={`h-[30px] rounded-[9px] px-3 text-[13px] font-medium ${FOCUS} ${days === n ? "bg-[var(--active)] text-[var(--ink)]" : "text-[var(--ink-2)]"}`}
                >
                  {n} days
                </button>
              ))}
            </div>
          </div>
          <label className="flex items-center gap-3 text-sm text-[var(--ink)]">
            <Toggle
              checked={workdays}
              onChange={setWorkdays}
              label="Workdays only"
            />
            Workdays only
          </label>
          <div
            role="region"
            aria-label="Free times"
            aria-live="polite"
            className="flex flex-col gap-2"
          >
            {failed ? (
              <p role="alert" className="text-[13px] text-[var(--hue-red-ink)]">
                Could not look. Try again in a moment.
              </p>
            ) : slots === null ? (
              <p className="text-[13px] text-[var(--ink-2)]">Looking…</p>
            ) : byDay.size === 0 ? (
              <p className="text-[13px] text-[var(--ink-2)]">
                No free time of that length in these days.
              </p>
            ) : (
              [...byDay].map(([date, list]) => (
                <div key={date} className="flex flex-col gap-1" data-day={date}>
                  <span className="text-[13px] font-medium text-[var(--ink)]">
                    {longDayLabel(date)}
                  </span>
                  <div className="flex flex-wrap gap-1.5">
                    {list.map((slot) => (
                      <button
                        key={slot.start}
                        type="button"
                        data-testid="free-slot"
                        aria-label={`${longDayLabel(date)}, ${clock(slot.start)} to ${clock(slot.end)}`}
                        onClick={() => {
                          const start = minutesOf(slot.start);
                          onPick(
                            date,
                            start,
                            Math.min(
                              minutesOf(slot.end) === 0
                                ? 1440
                                : minutesOf(slot.end),
                              start + length,
                            ),
                          );
                        }}
                        className={`h-[30px] rounded-full border border-[var(--line-2)] bg-[var(--paper)] px-3 text-[13px] text-[var(--ink)] hover:bg-[var(--hover)] ${FOCUS}`}
                      >
                        {clock(slot.start)}–{clock(slot.end)}
                      </button>
                    ))}
                  </div>
                </div>
              ))
            )}
          </div>
        </section>
      ) : null}
    </div>
  );
}
