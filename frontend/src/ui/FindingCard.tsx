/**
 * @file FindingCard.tsx
 * @description The finding row: a glass-like tile for the kind, the title, the line under it and the sentence it came from on hover/focus, and on the right the action ("Add to calendar", "Update", "Add to Drift"), or where it stands: "In the calendar", "Added to the calendar" with Open (the event it made) and Undo, "Copied for Drift". Findings are suggestions: nothing is added until a button is pressed. Used by Mail and the phone's mail sheet.
 * Used by: the mail reader, the thread view and Today's question card.
 */
import { ChromeIcon } from '@frameer/components';
import { LineIcon, type LineName } from '@frameer/icons/LineIcon';
import { AppLink } from '@frameer/shell/AppLink';
import type { Hue } from '@/api';
import type { FindingAction, FindingGlyph, FindingRow } from '@/lib/mailFindings';
import { hueVar } from '@/lib/hue';
import { IcsPickList, type IcsCalendar } from './IcsPickList';

const GLYPHS: Record<FindingGlyph, { line: LineName; hue: Hue }> = {
  event: { line: 'calendar', hue: 'blue' },
  car: { line: 'car', hue: 'orange' },
  pickup: { line: 'handoff', hue: 'orange' },
  invite: { line: 'invite', hue: 'teal' },
  ics: { line: 'calendar', hue: 'teal' },
};

const BUTTON = 'inline-flex h-8 max-sm:h-11 flex-shrink-0 items-center gap-1.5 rounded-full px-3 text-[13px] font-semibold outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)] disabled:cursor-not-allowed disabled:opacity-60';
const PRIMARY = `${BUTTON} bg-[var(--coral-strong)] text-white hover:opacity-90`;
const QUIET = `${BUTTON} border border-[var(--line-2)] bg-[var(--paper)] text-[var(--ink)] hover:bg-[var(--paper-2)]`;

export function Tile({ glyph }: { glyph: FindingGlyph }) {
  const { line, hue } = GLYPHS[glyph];
  return (
    <span aria-hidden="true" className="flex h-7 w-7 flex-shrink-0 items-center justify-center rounded-[9px]" style={{ background: hueVar(hue, 'fill'), color: hueVar(hue, 'ink'), boxShadow: `inset 0 0 0 1.5px ${hueVar(hue, 'stroke')}` }}>
      <LineIcon name={line} size={16} inherit />
    </span>
  );
}

export interface FindingCardProps {
  row: FindingRow;
  busy: boolean;
  onAction: (action: FindingAction) => void;
  onUndo: () => void;
  /** A calendar file's pick list adds its picked events (UIDs) to a calendar ("" is Family). */
  onAddPicked?: (uids: string[], calendar: string) => void;
  /** Calendars the person can add a file's events to. */
  calendars?: readonly IcsCalendar[];
}

export function FindingCard({ row, busy, onAction, onUndo, onAddPicked, calendars = [] }: FindingCardProps) {
  return (
    <li data-testid="finding" data-kind={row.kind} data-finding={row.id} className="border-b border-[var(--line)] last:border-b-0">
      <div className="flex min-h-[60px] items-center gap-3 px-3 py-2 max-sm:flex-wrap">
        <Tile glyph={row.glyph} />
        <div className="min-w-0 flex-1 max-sm:basis-[calc(100%-40px)]" title={row.evidence || undefined}>
          <p className="text-sm font-semibold leading-snug text-[var(--ink)]">{row.title}</p>
          {row.sub ? <p className="mt-0.5 text-[12.5px] leading-snug text-[var(--ink-2)]">{row.sub}</p> : null}
          {row.evidence ? <p className="mt-0.5 line-clamp-2 text-[12px] italic leading-snug text-[var(--ink-2)]">&ldquo;{row.evidence}&rdquo;</p> : null}
        </div>
        <div className="flex flex-shrink-0 flex-wrap items-center justify-end gap-2 max-sm:basis-full">
          {row.copied ? <span className="text-[13px] font-medium text-[var(--ink-2)]">Copied for Drift</span> : null}
          {row.done ? (
            <span role="status" className="inline-flex items-center gap-1 text-[13px] font-medium text-[var(--ink)]">
              <ChromeIcon name="check" size={15} aria-hidden="true" />
              {row.done}
            </span>
          ) : null}
          {row.open ? (
            <AppLink href={row.open} aria-label={`Open in the calendar: ${row.title}`} className={QUIET} data-testid="finding-open">
              Open
            </AppLink>
          ) : null}
          {row.canUndo ? (
            <button type="button" disabled={busy} onClick={onUndo} className={QUIET}>
              Undo
            </button>
          ) : null}
          {row.actions.map((action) => (
            <button
              key={action.id}
              type="button"
              disabled={busy || !action.enabled}
              onClick={() => onAction(action.id)}
              className={action.primary ? PRIMARY : QUIET}
            >
              {action.label}
            </button>
          ))}
          {(row.actions.length > 0 || row.ics) && !row.done ? (
            <button type="button" disabled={busy} aria-label={`Dismiss: ${row.title}`} onClick={() => onAction('dismiss')} className="flex h-8 w-8 max-sm:h-11 max-sm:w-11 items-center justify-center rounded-full text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
              <span aria-hidden="true" className="text-lg leading-none">&times;</span>
            </button>
          ) : null}
        </div>
      </div>
      {row.ics && onAddPicked ? <IcsPickList picks={row.ics} calendars={calendars} busy={busy} onAdd={onAddPicked} /> : null}
    </li>
  );
}
