/**
 * @file SwipeRow.tsx
 * @description A list row that slides sideways under a finger to do something at once: drag right to reveal `start`, left to reveal `end`; past the threshold (a third of the row, at least 72 px) on release the action runs and the row springs back, so the list (which re-renders without the row, or with its new state) is the answer. Pointer events only (touch and pen; a mouse never swipes), no dependency. A swipe is claimed only once it is mostly horizontal, so vertical scrolling and taps are untouched, and the click that follows a swipe is swallowed. `touch-action: pan-y` hands vertical panning to the browser. Under reduced motion the row does not slide: the action still runs.
 * Rules for callers: a swipe is never the only way. Every action must also be reachable by a visible control (a button, the row's menu), because a swipe cannot be found by keyboard or screen reader; the revealed backdrop is `aria-hidden`. A read-only row passes no `start` and no `end` (or `disabled`), and then renders its children untouched.
 * API: `<SwipeRow start={{ label, icon, onAct }} end={{ label, icon, onAct }} disabled className>{row}</SwipeRow>` (`className` on the clipping box: a rounded row passes `rounded-[inherit]`). `icon` is a LineIcon name. `label` is shown beside the icon (keep it to one short word). Put it inside the `li`/row container; it fills the width.
 * Used by: the thread list and the contacts list on the phone (O), and the phone calendar's events and care handoffs (P).
 */
import { useRef, useState, type ReactNode } from 'react';
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';

export interface SwipeAction {
  /** One short word: "Archive", "Call". */
  label: string;
  icon: LineName;
  onAct: () => void;
}

/** Pixels of movement before the gesture decides whether it is a swipe or a scroll. */
const SLOP = 10;
/** The least a swipe must travel to commit, in px. */
const MIN_COMMIT = 72;

function commitDistance(width: number): number {
  return Math.max(MIN_COMMIT, width / 3);
}

interface Gesture {
  id: number;
  x: number;
  y: number;
  /** null until the gesture is decided. */
  swiping: boolean | null;
  /** How far the row has slid: the release decides by it, not by the last render's `dx`, which lags when moves come faster than renders. */
  dx: number;
}

export function SwipeRow({ start, end, disabled, className = '', children }: { start?: SwipeAction; end?: SwipeAction; disabled?: boolean; className?: string; children: ReactNode }) {
  const [dx, setDx] = useState(0);
  const [dragging, setDragging] = useState(false);
  const [past, setPast] = useState(false);
  const gesture = useRef<Gesture | null>(null);
  const swallow = useRef(false);
  const box = useRef<HTMLDivElement>(null);
  if (disabled || (!start && !end)) return <>{children}</>;

  const reduced = typeof window !== 'undefined' && typeof window.matchMedia === 'function' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
  const width = () => box.current?.getBoundingClientRect().width || 320;
  const limit = (value: number) => Math.max(end ? -width() : 0, Math.min(start ? width() : 0, value));
  const finish = (commit: boolean, moved: number) => {
    gesture.current = null;
    setDragging(false);
    setDx(0);
    setPast(false);
    if (!commit) return;
    const action = moved > 0 ? start : end;
    action?.onAct();
  };

  const active = dx > 0 ? start : dx < 0 ? end : undefined;
  return (
    <div ref={box} className={`relative w-full overflow-hidden ${className}`} style={{ touchAction: 'pan-y' }} data-testid="swipe-row">
      {active ? (
        <div aria-hidden="true" className={`absolute inset-0 flex items-center px-5 ${dx > 0 ? 'justify-start' : 'justify-end'} ${past ? 'bg-[var(--coral-soft)] text-[var(--coral-ink)]' : 'bg-[var(--paper-3)] text-[var(--ink-2)]'}`} data-testid="swipe-backdrop">
          <span className="flex items-center gap-2 text-sm font-medium">
            <LineIcon name={active.icon} size={20} inherit />
            {active.label}
          </span>
        </div>
      ) : null}
      <div
        style={{ transform: reduced || dx === 0 ? undefined : `translateX(${dx}px)`, transition: dragging || reduced ? 'none' : 'transform 160ms ease-out' }}
        // The paper covers the backdrop only while the row is off its place; at rest the row's own fill (selected, current) shows through.
        className={`relative rounded-[inherit] ${dx !== 0 ? 'bg-[var(--paper)]' : ''}`}
        onPointerDown={(event) => {
          if (event.pointerType === 'mouse' || !event.isPrimary) return;
          gesture.current = { id: event.pointerId, x: event.clientX, y: event.clientY, swiping: null, dx: 0 };
          swallow.current = false;
        }}
        onPointerMove={(event) => {
          const g = gesture.current;
          if (!g || g.id !== event.pointerId) return;
          const mx = event.clientX - g.x;
          const my = event.clientY - g.y;
          if (g.swiping === null) {
            if (Math.abs(mx) < SLOP && Math.abs(my) < SLOP) return;
            g.swiping = Math.abs(mx) > Math.abs(my) * 1.5;
            if (!g.swiping) {
              gesture.current = null;
              return;
            }
            setDragging(true);
            try {
              event.currentTarget.setPointerCapture(event.pointerId);
            } catch {
              // A pointer that already ended (or a synthetic one) cannot be captured; the swipe still tracks over the row.
            }
          }
          const next = limit(mx);
          g.dx = next;
          setDx(next);
          setPast(Math.abs(next) >= commitDistance(width()));
        }}
        onPointerUp={(event) => {
          const g = gesture.current;
          if (!g || g.id !== event.pointerId) return;
          if (g.swiping) {
            swallow.current = true;
            // The click of this lift comes at once; one that never comes must not eat the next tap.
            window.setTimeout(() => (swallow.current = false), 100);
            finish(Math.abs(g.dx) >= commitDistance(width()), g.dx);
          } else gesture.current = null;
        }}
        onPointerCancel={() => {
          if (gesture.current?.swiping) finish(false, 0);
          gesture.current = null;
        }}
        onClickCapture={(event) => {
          if (!swallow.current) return;
          swallow.current = false;
          event.preventDefault();
          event.stopPropagation();
        }}
      >
        {children}
      </div>
    </div>
  );
}
