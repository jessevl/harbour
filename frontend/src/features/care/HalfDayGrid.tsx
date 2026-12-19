/**
 * @file HalfDayGrid.tsx
 * @description The half-day grid of Add care: a morning and an afternoon for each weekday. A half already held by other care is striped and named ("Daycare, already planned") and is not a stop; a chosen half is ringed; a free one shows a plus. It is one tab stop with the arrow keys moving over free cells (Space or Enter chooses), as a grid of buttons should.
 * Used by: Add care.
 */
import { useRef, type KeyboardEvent } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { CARE_KIND_BY_ID } from '@/generated/careKinds';
import { GRID_HALVES, GRID_WEEKDAYS, cellState, nextCell, toggle, type ArrowKey, type Pick, type Taken } from '@/lib/halfDays';
import { hueVar } from '@/lib/hue';
import { kindIcon } from '@/ui/care/careKind';
import type { Half } from '@/api/careTypes';
import type { CareKindId } from '@/generated/careKinds';

interface Props {
  taken: Taken;
  picks: readonly Pick[];
  /** The kind being added: a chosen half shows its drawing and hue. */
  kind: CareKindId;
  /** Words for a taken kind ("Oma at ours"). */
  takenWords: (kind: CareKindId) => string;
  onChange: (picks: Pick[]) => void;
}

const ARROWS = new Set<string>(['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown']);
const LONG = ['Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday'];
const HALF_WORD: Record<Half, string> = { am: 'Morning', pm: 'Afternoon' };

export function HalfDayGrid({ taken, picks, kind, takenWords, onChange }: Props) {
  const refs = useRef(new Map<string, HTMLButtonElement>());
  const key = (weekday: number, half: Half) => `${weekday}-${half}`;
  const firstFree = (() => {
    for (const half of GRID_HALVES) for (const weekday of GRID_WEEKDAYS) if (cellState(taken, picks, weekday, half) !== 'taken') return key(weekday, half);
    return '';
  })();
  const stop = picks[0] ? key(picks[0].weekday, picks[0].half) : firstFree;

  const onKey = (event: KeyboardEvent, at: Pick) => {
    if (!ARROWS.has(event.key)) return;
    event.preventDefault();
    const next = nextCell(taken, at, event.key as ArrowKey);
    refs.current.get(key(next.weekday, next.half))?.focus();
  };

  const def = CARE_KIND_BY_ID[kind];
  return (
    <div role="group" aria-label="Which half days" className="grid items-center gap-1.5" style={{ gridTemplateColumns: '88px repeat(5, minmax(0, 1fr))' }}>
      <span />
      {GRID_WEEKDAYS.map((weekday) => (
        <span key={weekday} aria-hidden="true" className="text-center text-[11px] font-semibold uppercase tracking-[0.08em] text-[var(--ink-2)]">
          {LONG[weekday - 1]?.slice(0, 3)}
        </span>
      ))}
      {GRID_HALVES.map((half) => (
        <div key={half} className="contents">
          <span className="text-[12.5px] text-[var(--ink-2)]">{HALF_WORD[half]}</span>
          {GRID_WEEKDAYS.map((weekday) => {
            const state = cellState(taken, picks, weekday, half);
            const takenKind = taken[weekday - 1]?.[half];
            const name = `${LONG[weekday - 1]} ${half === 'am' ? 'morning' : 'afternoon'}`;
            if (state === 'taken' && takenKind) {
              const hue = CARE_KIND_BY_ID[takenKind].hue;
              return (
                <span
                  key={weekday}
                  role="img"
                  aria-label={`${name}: ${takenWords(takenKind)}, already planned`}
                  title={takenWords(takenKind)}
                  className="flex h-10 items-center justify-center gap-1 rounded-[10px] text-[11.5px] font-semibold"
                  style={{ background: `repeating-linear-gradient(135deg, ${hueVar(hue, 'fill')} 0 6px, var(--paper-2) 6px 12px)`, color: hueVar(hue, 'ink') }}
                >
                  <LineIcon name={kindIcon(takenKind)} size={14} inherit />
                  <span className="truncate">{takenWords(takenKind)}</span>
                </span>
              );
            }
            const on = state === 'on';
            return (
              <button
                key={weekday}
                ref={(el) => {
                  if (el) refs.current.set(key(weekday, half), el);
                  else refs.current.delete(key(weekday, half));
                }}
                type="button"
                aria-pressed={on}
                aria-label={name}
                tabIndex={stop === key(weekday, half) ? 0 : -1}
                onClick={() => onChange(toggle(taken, picks, weekday, half))}
                onKeyDown={(event) => onKey(event, { weekday, half })}
                className={`flex h-10 items-center justify-center gap-1 rounded-[10px] text-xs font-semibold outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] ${on ? '' : 'text-[var(--ink-2)] shadow-[inset_0_0_0_1.5px_var(--line-2)] hover:bg-[var(--hover)]'}`}
                style={on ? { background: hueVar(def.hue, 'fill'), color: hueVar(def.hue, 'ink'), boxShadow: '0 0 0 2px var(--coral-line)' } : undefined}
              >
                {on ? <LineIcon name={kindIcon(kind)} size={15} inherit /> : <span aria-hidden="true" className="text-base leading-none">+</span>}
              </button>
            );
          })}
        </div>
      ))}
    </div>
  );
}
