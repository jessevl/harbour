/**
 * @file FreeTimes.tsx
 * @description "Free times" in the compose bar: a button with the calendar icon and the words, and a popover titled "Insert when you're all free". It asks who (you, who is always in, and each adult on To and Cc, as toggles), how long (30 minutes, 1 hour, 2 hours), shows the sentence it would write for the next seven days and inserts it at the cursor with Insert. It writes text and makes no event. With no time it says "No time when you're all free in the next week."
 * Used by: the compose view.
 */
import { memo, useEffect, useMemo, useRef, useState } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { freeTimes } from '@/api/composeApi';
import type { Person } from '@/api/types';
import { nowIn } from '@/lib/calendarDates';

const LENGTHS = [
  { minutes: 30, label: '30 min' },
  { minutes: 60, label: '1 hour' },
  { minutes: 120, label: '2 hours' },
] as const;

const CHIP = 'inline-flex h-8 items-center rounded-full border px-3 text-[13px] outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const OFF = 'border-[var(--line-2)] text-[var(--ink-2)] hover:bg-[var(--hover)]';
const ON = 'border-[var(--coral-line)] bg-[var(--hover)] text-[var(--ink)]';

type Preview = { state: 'loading' } | { state: 'empty' } | { state: 'failed' } | { state: 'text'; text: string };
/** An answer with the question it answers, so a changed question reads as loading without resetting state in an effect. */
interface Answer {
  key: string;
  preview: Preview;
}

/** The household adults whose address is on To or Cc: the people whose calendars can be asked besides yours. */
function recipientAdults(people: readonly Person[], addresses: readonly string[], me: string | undefined): Person[] {
  const wanted = new Set(addresses.map((a) => a.toLowerCase()));
  return people.filter((p) => p.role === 'adult' && p.id !== me && p.email !== '' && wanted.has(p.email.toLowerCase()));
}

export const FreeTimes = memo(function FreeTimes({ people, addresses, me, tz, draft, onInsert }: { people: readonly Person[]; addresses: readonly string[]; me: string | undefined; tz: string; draft?: string; onInsert: (text: string) => void }) {
  const [open, setOpen] = useState(false);
  const [minutes, setMinutes] = useState<number>(60);
  const [left, setLeft] = useState<readonly string[]>([]);
  const [answer, setAnswer] = useState<Answer | null>(null);
  const box = useRef<HTMLSpanElement>(null);

  const candidates = useMemo(() => recipientAdults(people, addresses, me), [people, addresses, me]);
  const who = useMemo(() => candidates.filter((p) => !left.includes(p.id)).map((p) => p.id), [candidates, left]);
  const whoKey = who.join(',');
  const key = `${minutes}|${whoKey}|${tz}`;
  const preview: Preview = answer && answer.key === key ? answer.preview : { state: 'loading' };

  useEffect(() => {
    if (!open) return;
    const onDown = (event: MouseEvent) => {
      if (box.current && event.target instanceof Node && !box.current.contains(event.target)) setOpen(false);
    };
    const onKey = (event: globalThis.KeyboardEvent) => {
      if (event.key === 'Escape') setOpen(false);
    };
    document.addEventListener('mousedown', onDown);
    document.addEventListener('keydown', onKey);
    return () => {
      document.removeEventListener('mousedown', onDown);
      document.removeEventListener('keydown', onKey);
    };
  }, [open]);

  useEffect(() => {
    if (!open) return;
    let current = true;
    freeTimes({ from: nowIn(tz).date, days: 7, minutes, people: whoKey === '' ? [] : whoKey.split(','), ...(draft ? { draft } : {}) })
      .then((got) => {
        if (current) setAnswer({ key, preview: got.text === '' ? { state: 'empty' } : { state: 'text', text: got.text } });
      })
      .catch(() => {
        if (current) setAnswer({ key, preview: { state: 'failed' } });
      });
    return () => {
      current = false;
    };
  }, [open, minutes, whoKey, tz, key, draft]);

  const toggle = (id: string) => setLeft((l) => (l.includes(id) ? l.filter((x) => x !== id) : [...l, id]));

  return (
    <span ref={box} className="relative inline-flex">
      <button
        type="button"
        title="Insert when you’re all free"
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
        className="inline-flex h-9 items-center gap-1.5 rounded-full border max-md:h-11 max-md:gap-1 max-md:px-2.5 border-[var(--line-2)] px-3 text-[13px] text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]"
      >
        <LineIcon name="calendar" size={18} inherit />
        <span className="whitespace-nowrap">Free times</span>
      </button>
      {open ? (
        <div role="dialog" aria-label="Insert when you’re all free" className="absolute bottom-12 left-0 z-30 flex w-[320px] max-md:fixed max-md:inset-x-3 max-md:bottom-24 max-md:w-auto flex-col gap-3 rounded-[var(--radius-list)] border border-[var(--line-2)] bg-[var(--paper)] p-3 shadow-[var(--shadow-pill)]">
          <h2 className="text-[14.5px] font-semibold text-[var(--ink)]">Insert when you’re all free</h2>
          <div role="group" aria-label="Who" className="flex flex-wrap gap-1.5">
            <button type="button" aria-pressed="true" disabled className={`${CHIP} ${ON} opacity-70`}>
              You
            </button>
            {candidates.map((p) => {
              const on = who.includes(p.id);
              return (
                <button key={p.id} type="button" aria-pressed={on} onClick={() => toggle(p.id)} className={`${CHIP} ${on ? ON : OFF}`}>
                  {p.name.split(' ')[0]}
                </button>
              );
            })}
          </div>
          <div role="group" aria-label="How long" className="flex gap-1.5">
            {LENGTHS.map((l) => (
              <button key={l.minutes} type="button" aria-pressed={minutes === l.minutes} onClick={() => setMinutes(l.minutes)} className={`${CHIP} ${minutes === l.minutes ? ON : OFF}`}>
                {l.label}
              </button>
            ))}
          </div>
          <p role="status" data-testid="free-preview" className="min-h-[3.5rem] text-[13px] leading-relaxed text-[var(--ink-2)]">
            {preview.state === 'loading' ? 'Looking at the next seven days…' : null}
            {preview.state === 'empty' ? 'No time when you’re all free in the next week.' : null}
            {preview.state === 'failed' ? 'Your free times could not be read.' : null}
            {preview.state === 'text' ? preview.text : null}
          </p>
          <button
            type="button"
            disabled={preview.state !== 'text'}
            onClick={() => {
              if (preview.state !== 'text') return;
              onInsert(preview.text);
              setOpen(false);
            }}
            className="h-9 rounded-full bg-[var(--coral-strong)] text-[13px] font-semibold text-white outline-none hover:opacity-90 focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:opacity-60"
          >
            Insert
          </button>
        </div>
      ) : null}
    </span>
  );
});
