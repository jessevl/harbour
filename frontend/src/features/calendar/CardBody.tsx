/**
 * @file CardBody.tsx
 * @description The inside of the event card: a compact summary, not a form. The title (a click makes it a field), one line with the day and times ("Wed 9 Dec · 16:00–17:00"), the same time in the event's own zone when it has one ("10:00–11:00 New York"), the calendar, who it is for, the guests as chips with their answers, the place, the call, and the actions (Delete, Duplicate, More options, all with words). A press on a line turns it into its editor in place (the editors are the panel's own fields, handed in as nodes), a second press folds it back. The card is as tall as its lines and never scrolls at 900 px; More options opens the full sheet.
 * Used by: EventPanel (in the card).
 */
import { useState, type ReactNode } from 'react';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { LineName } from '@frameer/icons/LineIcon';
import { SaveIndicator } from '@frameer/components/ui/SaveIndicator';
import { answerLabel, type Guest } from '@/lib/guests';
import { TitleField } from '@/ui/TitleField';
import { FIELD } from '@/ui/fields';
import { whenLine } from './cardWords';
import { zoneRangeWords, type EditFields } from './eventEdit';
import type { SaveStatus } from './useEventDraft';

type Editing = 'when' | 'for' | 'guests' | 'place' | 'call' | null;

interface Props {
  draft: EditFields;
  tz: string;
  /** The line under the title: the calendar the event is in, or where it came from. */
  origin: ReactNode;
  /** The notice and the choice of where changes go that sit above the lines. */
  top: ReactNode;
  /** Who it is for: shown as words; empty when the event is for nobody and the calendar is not the family's. */
  forNames: string;
  /** The editors, rendered by the panel with its own fields. */
  whenEditor: ReactNode;
  forEditor: ReactNode;
  guestsEditor: ReactNode;
  /** The call's Join and Remove, when the event has a call. */
  callLine: ReactNode;
  /** The choice of how to add a call (Jitsi, a pasted link). */
  callEditor: ReactNode;
  hasCall: boolean;
  guests: readonly Guest[];
  /** Whether the event is all day (no time line to show a zone for). */
  timed: boolean;
  type: (change: { title?: string; place?: string }) => void;
  flush: () => void;
  status: SaveStatus;
  offline: boolean;
  problem: string | null;
  onSave: () => void;
  deleteLabel: string;
  onDelete: () => void;
  onDuplicate: (() => void) | undefined;
  onMore: () => void;
  moreHint: string;
  /** In place of the actions while Delete asks whether to tell the guests. */
  asking: ReactNode;
}

const ROW = 'flex min-h-9 w-full min-w-0 items-center gap-2.5 rounded-[var(--radius-glyph)] px-2 py-1.5 text-left text-[14px] text-[var(--ink)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';
const ACT = 'inline-flex h-9 items-center gap-1.5 rounded-full px-3 text-[13px] font-medium outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

function Glyph({ name }: { name: LineName }) {
  return <LineIcon name={name} size={16} className="flex-shrink-0 text-[var(--ink-2)]" />;
}

export function CardBody(props: Props) {
  const { draft, tz, timed, guests, flush } = props;
  const [editing, setEditing] = useState<Editing>(null);
  const toggle = (next: Exclude<Editing, null>) => setEditing((now) => (now === next ? null : next));
  const zone = timed ? zoneRangeWords(draft.day, draft.start, draft.endDay, draft.end, tz, draft.zone ?? tz) : null;
  const there = zone?.split(' · ')[0] ?? '';
  const done = () => {
    flush();
    setEditing(null);
  };

  return (
    <div className="flex flex-col gap-1 px-3 pb-2 pt-3" data-testid="card-body">
      {props.top}
      <div className="pl-2 pr-9">
        {/* Always the field (a heading look): a click puts the caret in it, which is the editor in place. */}
        <TitleField value={draft.title} onChange={(title) => props.type({ title })} onBlur={flush} onEnter={flush} placeholder="Add a title" />
        <div className="mt-0.5 flex min-w-0 items-center gap-2 text-[13px] text-[var(--ink-2)]">
          <span className="min-w-0 flex-1">{props.origin}</span>
          <SaveIndicator testId="save-status" status={props.status} variant="check" labels={{ saving: 'Saving…', saved: props.offline ? 'Saved on this device' : 'Saved' }} problem={props.problem} />
          {props.status === 'failed' ? (
            <button type="button" onClick={props.onSave} className="h-7 rounded-full px-2 text-[12.5px] font-medium text-[var(--ink)] hover:bg-[var(--hover)]">
              Try again
            </button>
          ) : null}
        </div>
      </div>

      <div className="mt-1 flex flex-col">
        <button type="button" aria-expanded={editing === 'when'} aria-label={`When: ${whenLine(draft)}`} onClick={() => toggle('when')} className={ROW} data-testid="card-when">
          <Glyph name="today" />
          <span className="min-w-0 flex-1">{whenLine(draft)}</span>
        </button>
        {zone && editing !== 'when' ? (
          <button type="button" onClick={() => toggle('when')} aria-label={`Time zone: ${there}`} className={ROW} data-testid="card-zone">
            <Glyph name="globe" />
            <span className="min-w-0 flex-1">{there}</span>
          </button>
        ) : null}
        {editing === 'when' ? <div className="px-1 pb-2 pt-1">{props.whenEditor}</div> : null}

        {props.forNames !== '' || editing === 'for' ? (
          <>
            <button type="button" aria-expanded={editing === 'for'} aria-label={`For: ${props.forNames}`} onClick={() => toggle('for')} className={ROW}>
              <Glyph name="family" />
              <span className="min-w-0 flex-1 truncate">{props.forNames}</span>
            </button>
            {editing === 'for' ? <div className="px-1 pb-2 pt-1">{props.forEditor}</div> : null}
          </>
        ) : null}

        <button type="button" aria-expanded={editing === 'guests'} aria-label={guests.length > 0 ? 'Guests' : 'Add guests'} onClick={() => toggle('guests')} className={`${ROW} items-start`} data-testid="card-guests">
          <span className="pt-0.5"><Glyph name="people" /></span>
          {guests.length > 0 ? (
            <ul aria-label="Guest answers" className="flex min-w-0 flex-1 flex-wrap gap-1.5">
              {guests.map((guest) => (
                <li key={guest.email} className="inline-flex max-w-full items-center gap-1.5 rounded-full border border-[var(--line)] bg-[var(--paper-2)] py-0.5 pl-1 pr-2.5 text-[13px]">
                  <span aria-hidden="true" className="flex h-5 w-5 flex-shrink-0 items-center justify-center rounded-full bg-[var(--paper-3)] text-[11px] font-semibold text-[var(--ink-2)]">
                    {(guest.name || guest.email).slice(0, 1).toUpperCase()}
                  </span>
                  <span className="min-w-0 truncate">{guest.name || guest.email}</span>
                  <span className="flex-shrink-0 text-[12px] text-[var(--ink-2)]">· {answerLabel(guest.partstat)}</span>
                </li>
              ))}
            </ul>
          ) : (
            <span className="text-[var(--ink-2)]">Add guests</span>
          )}
        </button>
        {editing === 'guests' ? <div className="px-1 pb-2 pt-1">{props.guestsEditor}</div> : null}

        {editing === 'place' ? (
          <div className="flex items-center gap-2.5 px-2 py-1">
            <Glyph name="places" />
            <input
              autoFocus
              value={draft.place}
              onChange={(event) => props.type({ place: event.target.value })}
              onBlur={done}
              onKeyDown={(event) => {
                if (event.key === 'Enter') {
                  event.preventDefault();
                  done();
                }
              }}
              aria-label="Place"
              placeholder="Add a place"
              className={`${FIELD} min-w-0 flex-1`}
            />
          </div>
        ) : (
          <button type="button" onClick={() => setEditing('place')} aria-label={draft.place ? `Place: ${draft.place}` : 'Add a place'} className={ROW} data-testid="card-place">
            <Glyph name="places" />
            <span className={`min-w-0 flex-1 truncate ${draft.place ? '' : 'text-[var(--ink-2)]'}`}>{draft.place || 'Add a place'}</span>
          </button>
        )}
        {props.hasCall ? (
          <div className="flex min-h-9 items-center gap-2.5 px-2 py-1">
            <Glyph name="videocall" />
            {props.callLine}
          </div>
        ) : (
          <>
            <button type="button" aria-expanded={editing === 'call'} onClick={() => toggle('call')} className={ROW}>
              <Glyph name="videocall" />
              <span className="min-w-0 flex-1 text-[var(--ink-2)]">Add video call</span>
            </button>
            {editing === 'call' ? <div className="px-1 pb-2 pt-1">{props.callEditor}</div> : null}
          </>
        )}
      </div>

      <div className="mt-1 flex items-center gap-1 border-t border-[var(--line)] pt-2" data-testid="panel-footer">
        {props.asking ?? (
          <>
            <button type="button" onClick={props.onDelete} aria-label={props.deleteLabel} title={props.deleteLabel} className={`${ACT} text-[var(--coral-ink)]`}>
              <LineIcon name="trash" size={16} inherit />
              Delete
            </button>
            {props.onDuplicate ? (
              <button type="button" onClick={props.onDuplicate} aria-label="Duplicate" title="Duplicate" className={`${ACT} text-[var(--ink)]`}>
                <LineIcon name="copy" size={16} inherit />
                Duplicate
              </button>
            ) : null}
            <span className="flex-1" />
            <button type="button" onClick={props.onMore} title={props.moreHint} className={`${ACT} text-[var(--ink-2)] hover:text-[var(--ink)]`}>
              More options
              <LineIcon name="chevronright" size={14} inherit />
            </button>
          </>
        )}
      </div>
    </div>
  );
}
