/**
 * @file QuickActionsSettings.tsx
 * @description Settings › Mail list › Quick actions: a picture of a mail row with its hover slots (four, then the fixed … menu) and, for the phone, a row with its two swipe slots (right and left). A slot is pressed to choose it (coral ring), and the icon chips under the pictures fill it; an action already in another hover slot moves to this one (lib/quickActions placeAction), "None" empties it, and the round arrow goes back to the defaults. The phone shows only the swipe row (it has no hover). Kept on the person, so every device has the same row (stores/myQuickActions); a pick shows at once while it saves.
 * Used by: MailListSettings.
 */
import { useState } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import { useIsMobile } from '@frameer/shell/useShellMode';
import { actionIn, HOVER_SLOTS, placeAction, QUICK_ACTIONS, quickInfo, type QuickAction, type QuickSlot as Slot } from '@/lib/quickActions';
import { saveQuickActions, useQuickActions } from '@/stores/myQuickActions';

const same = (a: Slot, b: Slot) => (a.kind === 'hover' ? b.kind === 'hover' && a.index === b.index : b.kind === 'swipe' && a.side === b.side);

const FOCUS = 'outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

/** One round slot of the hover picture: its action's icon, a dashed ring when empty, coral while it is being chosen. */
function HoverSlot({ action, index, active, onPick }: { action: QuickAction | null; index: number; active: boolean; onPick: () => void }) {
  const info = action ? quickInfo(action) : null;
  return (
    <button
      type="button"
      aria-pressed={active}
      aria-label={`Hover action ${index + 1}: ${info ? info.label : 'none'}`}
      title={info ? info.label : 'Empty'}
      onClick={onPick}
      data-testid={`qa-slot-hover-${index}`}
      className={`flex h-9 w-9 flex-shrink-0 items-center justify-center rounded-full transition-colors ${FOCUS} ${
        active
          ? 'bg-[var(--coral-soft)] text-[var(--coral-ink)] shadow-[inset_0_0_0_2px_var(--coral)]'
          : info
            ? 'bg-[var(--paper)] text-[var(--ink)] shadow-[inset_0_0_0_1px_var(--line-2)] hover:bg-[var(--paper-2)]'
            : 'text-[var(--ink-2)] outline-dashed outline-1 -outline-offset-1 outline-[var(--line-2)] hover:bg-[var(--paper)]'
      }`}
    >
      <LineIcon name={info ? info.line : 'plus'} size={17} inherit />
    </button>
  );
}

/** A miniature row's dot, avatar and words, drawn in bars. */
function RowSketch() {
  return (
    <span aria-hidden="true" className="flex min-w-0 flex-1 items-center gap-2.5">
      <span className="h-2 w-2 flex-shrink-0 rounded-full bg-[var(--coral)]" />
      <span className="h-8 w-8 flex-shrink-0 rounded-full bg-[var(--paper-3)]" />
      <span className="flex min-w-0 flex-1 flex-col gap-1.5">
        <span className="h-2 w-2/5 rounded-full bg-[var(--ink-2)] opacity-50" />
        <span className="h-1.5 w-4/5 rounded-full bg-[var(--paper-3)]" />
      </span>
    </span>
  );
}

/** A swipe slot of the phone picture: the action that shows under the finger as the row slides, with the way to swipe. */
function SwipeSlot({ side, action, active, onPick }: { side: 'right' | 'left'; action: QuickAction | null; active: boolean; onPick: () => void }) {
  const info = action ? quickInfo(action) : null;
  const arrow = <LineIcon name={side === 'right' ? 'arrowright' : 'arrowleft'} size={13} inherit />;
  return (
    <button
      type="button"
      aria-pressed={active}
      aria-label={`Swipe ${side}: ${info ? info.label : 'none'}`}
      onClick={onPick}
      data-testid={`qa-slot-swipe-${side}`}
      className={`flex h-[60px] w-[92px] flex-shrink-0 flex-col items-center justify-center gap-1 text-[11.5px] font-medium transition-colors ${FOCUS} ${
        active ? 'bg-[var(--coral-soft)] text-[var(--coral-ink)] shadow-[inset_0_0_0_2px_var(--coral)]' : 'bg-[var(--paper-3)] text-[var(--ink)] hover:bg-[var(--hover)]'
      } ${side === 'right' ? 'rounded-l-[calc(var(--radius-list)-4px)]' : 'rounded-r-[calc(var(--radius-list)-4px)]'}`}
    >
      <LineIcon name={info ? info.line : 'plus'} size={18} inherit />
      <span className="flex items-center gap-0.5 opacity-80">
        {side === 'left' ? arrow : null}
        {info ? info.label : 'None'}
        {side === 'right' ? arrow : null}
      </span>
    </button>
  );
}

const CARD = 'flex min-w-0 flex-col gap-2.5 rounded-[var(--radius-card)] bg-[var(--paper-2)] p-3 shadow-[inset_0_0_0_1px_var(--line)]';
const KICK = 'flex items-center gap-1.5 px-0.5 text-[12.5px] font-semibold text-[var(--ink)]';
const CHIP = `inline-flex h-9 items-center gap-1.5 rounded-full px-3 text-[13px] font-medium max-md:h-11 ${FOCUS}`;

export function QuickActionsSettings() {
  const phone = useIsMobile();
  const choice = useQuickActions();
  const { hover, swipeRight: right, swipeLeft: left } = choice;
  const [active, setActive] = useState<Slot>(phone ? { kind: 'swipe', side: 'right' } : { kind: 'hover', index: 0 });
  const current = actionIn(choice, active);
  const choose = (action: QuickAction | null) => {
    const next = placeAction(choice, active, action);
    void saveQuickActions(next);
    // A pick past the tray's end lands in its first free slot: the ring follows the action there.
    if (active.kind === 'hover' && action !== null) setActive({ kind: 'hover', index: next.hover.indexOf(action) });
  };
  const slots = Array.from({ length: HOVER_SLOTS }, (_, i) => hover[i] ?? null);

  return (
    <div className="space-y-3">
      <div className={`grid gap-3 ${phone ? '' : 'grid-cols-2'}`}>
        {phone ? null : (
          <div className={CARD} data-testid="qa-hover">
            <span className={KICK}>
              <LineIcon name="monitor" size={15} inherit /> On hover
            </span>
            <div className="rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] p-1">
              <div className="flex h-[60px] items-center gap-1 rounded-[calc(var(--radius-list)-4px)] bg-[var(--hover)] pl-3 pr-1.5">
                <RowSketch />
                {slots.map((action, index) => (
                  <HoverSlot key={index} action={action} index={index} active={same(active, { kind: 'hover', index })} onPick={() => setActive({ kind: 'hover', index })} />
                ))}
                <span aria-hidden="true" title="More, always there" className="flex h-9 w-7 flex-shrink-0 items-center justify-center text-[var(--ink-2)] opacity-60">
                  <LineIcon name="more" size={17} inherit />
                </span>
              </div>
            </div>
          </div>
        )}
        <div className={CARD} data-testid="qa-swipe">
          <span className={KICK}>
            <LineIcon name="smartphone" size={15} inherit /> Swipe on a phone
          </span>
          <div className="rounded-[var(--radius-list)] border border-[var(--line)] bg-[var(--paper)] p-1">
            <div className="flex items-center rounded-[calc(var(--radius-list)-4px)]">
              <SwipeSlot side="right" action={right} active={same(active, { kind: 'swipe', side: 'right' })} onPick={() => setActive({ kind: 'swipe', side: 'right' })} />
              <span className="flex min-w-0 flex-1 px-3">
                <RowSketch />
              </span>
              <SwipeSlot side="left" action={left} active={same(active, { kind: 'swipe', side: 'left' })} onPick={() => setActive({ kind: 'swipe', side: 'left' })} />
            </div>
          </div>
        </div>
      </div>
      <div role="group" aria-label="Choose the action for the chosen slot" className="flex flex-wrap items-center gap-1.5" data-testid="qa-chips">
        {QUICK_ACTIONS.map((action) => {
          const on = current === action.id;
          // An action in another hover slot is dimmed: picking it moves it here.
          const elsewhere = active.kind === 'hover' && !on && hover.includes(action.id);
          return (
            <button
              key={action.id}
              type="button"
              aria-pressed={on}
              onClick={() => choose(action.id)}
              className={`${CHIP} ${on ? 'bg-[var(--coral-soft)] text-[var(--coral-ink)] shadow-[inset_0_0_0_1px_var(--coral-line)]' : 'bg-[var(--paper)] text-[var(--ink)] shadow-[inset_0_0_0_1px_var(--line-2)] hover:bg-[var(--hover)]'} ${elsewhere ? 'opacity-60' : ''}`}
            >
              <LineIcon name={action.line} size={16} inherit />
              {action.label}
            </button>
          );
        })}
        <button type="button" aria-pressed={current === null} onClick={() => choose(null)} className={`${CHIP} ${current === null ? 'bg-[var(--paper-3)] text-[var(--ink)]' : 'text-[var(--ink-2)] hover:bg-[var(--hover)]'}`}>
          <LineIcon name="close" size={15} inherit />
          None
        </button>
        <button type="button" aria-label="Back to the defaults" title="Back to the defaults" onClick={() => void saveQuickActions(null)} className={`ml-auto inline-flex h-9 w-9 items-center justify-center rounded-full text-[var(--ink-2)] hover:bg-[var(--hover)] max-md:h-11 max-md:w-11 ${FOCUS}`}>
          <LineIcon name="undo" size={16} inherit />
        </button>
      </div>
    </div>
  );
}
