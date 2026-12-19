/**
 * @file ChipEntry.tsx
 * @description Typed entry: one line that is parsed as you type, into words highlighted in place (people in their hue, a repeat with its days and times as one orange highlight, the place in teal) and a row of chips you can still change: click a chip to select its words in the line, flip the calendar. Enter creates, Tab asks for the full panel, Esc cancels. The parse is `parseEntry` of lib/when; what leaves is the text, the moment it was parsed and the edits, which is what the server parses again.
 * Used by: the calendar page (the New event card) and, later, the Today screen's quick add.
 */
import { calendarKindName, calendarOf } from '@/lib/calendarDefault';
import { useMemo, useRef, useState, type KeyboardEvent } from 'react';
import { ChromeIcon } from '@frameer/components';
import { LineIcon } from '@frameer/icons/LineIcon';
import type { EventFields } from '@/api/davTypes';
import type { Hue, Person } from '@/api/types';
import { dayLabel, durationLabel } from '@/lib/calendarDates';
import { hueVar } from '@/lib/hue';
import { describeRepeat } from '@/lib/repeatWords';
import { parseEntry, type WhenContext, type WhenParse } from '@/lib/when';
import type { Span } from '@/lib/when/types';
import { highlightPieces } from './chipHighlight';
import { PersonChip } from './PersonChip';

export interface EntrySubmit {
  text: string;
  now: string;
  parse: WhenParse;
  /** Fields a chip changed: they replace what the parse gave. */
  edits: EventFields;
  calendar: 'family' | 'personal';
}

interface Props {
  ctx: WhenContext;
  people: readonly Person[];
  onSubmit: (entry: EntrySubmit) => void;
  onCancel: () => void;
  /** Tab: open the full panel with what is typed so far. */
  onMore: (text: string, parse: WhenParse) => void;
}

const CHIP = 'inline-flex h-[26px] items-center gap-[5px] rounded-full px-[9px] text-[13px] font-medium whitespace-nowrap outline-none focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]';

function Chip({ hue, children, onClick, label }: { hue: Hue; children: React.ReactNode; onClick?: () => void; label?: string }) {
  const style = { background: hueVar(hue, 'fill'), color: hueVar(hue, 'ink') };
  return onClick ? (
    <button type="button" onClick={onClick} aria-label={label} className={CHIP} style={style}>
      {children}
    </button>
  ) : (
    <span className={CHIP} style={style}>
      {children}
    </span>
  );
}

function whenWords(parse: WhenParse, tz: string): { date: string | null; time: string | null } {
  if (!parse.start) return { date: null, time: null };
  const day = parse.start.slice(0, 10);
  const date = parse.repeat ? `${describeRepeat(parse.repeat.rrule)} from ${dayLabel(day).split(' ').slice(1).join(' ')}` : dayLabel(day);
  if (parse.allDay) return { date, time: 'All day' };
  const from = parse.start.slice(11, 16);
  const to = parse.end?.slice(11, 16);
  const prefix = parse.timeHint === 'around' ? 'Around ' : parse.timeHint === 'by' ? 'By ' : '';
  const zone = parse.tzid !== tz ? ` ${(parse.tzid.split('/').at(-1) ?? parse.tzid).replace(/_/g, ' ')}` : '';
  return { date, time: (to ? `${from} to ${to}` : `${prefix}${from}`) + zone };
}

export function ChipEntry({ ctx, people, onSubmit, onCancel, onMore }: Props) {
  const [text, setText] = useState('');
  const [calendar, setCalendar] = useState<'family' | 'personal' | null>(null);
  const input = useRef<HTMLInputElement>(null);
  const parse = useMemo(() => parseEntry(text, ctx), [text, ctx]);
  const pieces = useMemo(() => highlightPieces(text, parse.spans, people), [text, parse.spans, people]);
  const chosenCalendar = calendar ?? calendarOf(parse);
  const words = whenWords(parse, ctx.tz);

  const select = (span: Span | undefined) => {
    if (!span || !input.current) return;
    input.current.focus();
    input.current.setSelectionRange(span.start, span.end);
  };
  const spanOf = (kind: Span['kind']) => parse.spans.find((s) => s.kind === kind);

  const submit = () => {
    if (text.trim() === '') return;
    onSubmit({ text, now: ctx.now, parse, edits: {}, calendar: chosenCalendar });
  };

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.key === 'Enter') {
      event.preventDefault();
      submit();
    } else if (event.key === 'Escape') {
      event.preventDefault();
      onCancel();
    } else if (event.key === 'Tab' && !event.shiftKey) {
      event.preventDefault();
      onMore(text, parse);
    }
  };

  const nodes: React.ReactNode[] = [];
  let cursor = 0;
  for (const piece of pieces) {
    nodes.push(text.slice(cursor, piece.start));
    nodes.push(
      <mark key={piece.start} className="rounded-[5px] px-[3px] py-px" style={{ background: hueVar(piece.hue, 'fill'), color: hueVar(piece.hue, 'ink') }}>
        {text.slice(piece.start, piece.end)}
      </mark>,
    );
    cursor = piece.end;
  }
  nodes.push(text.slice(cursor));

  const forPeople = parse.for.map((id) => people.find((p) => p.id === id)).filter((p): p is Person => p !== undefined);
  const placeSpan = spanOf('place');
  const dateSpans = parse.spans.filter((s) => s.kind === 'date' || s.kind === 'repeat');

  return (
    <section aria-label="New event" className="flex flex-col gap-2.5 px-[22px] pb-4 pt-3.5" data-testid="chip-entry">
      <div className="flex h-10 items-center gap-2.5 rounded-full border border-[var(--coral-line)] bg-[var(--paper)] pl-3 pr-2 shadow-[0_0_0_4px_var(--coral-soft)]">
        <ChromeIcon name="plus" size={18} className="flex-shrink-0 text-[var(--coral)]" />
        <div className="relative h-full min-w-0 flex-1 text-sm">
          <div aria-hidden="true" className="pointer-events-none absolute inset-0 flex items-center overflow-hidden whitespace-pre text-[var(--ink)]">
            {nodes}
          </div>
          <input
            ref={input}
            autoFocus
            type="text"
            value={text}
            onChange={(event) => setText(event.target.value)}
            onKeyDown={onKeyDown}
            aria-label="New event"
            placeholder="Football Tim every wed 16:45 to 18:15 at VV Parkland"
            spellCheck={false}
            autoComplete="off"
            className="absolute inset-0 w-full bg-transparent text-sm text-transparent caret-[var(--ink)] outline-none placeholder:text-[var(--ink-2)]"
          />
        </div>
        <button type="button" onClick={submit} aria-label="Create event" className="flex h-6 min-w-6 items-center justify-center rounded-md border border-[var(--line-2)] px-1.5 text-xs text-[var(--ink-2)] outline-none hover:bg-[var(--hover)] focus-visible:ring-2 focus-visible:ring-[var(--coral-line)]">
          ↵
        </button>
      </div>

      <ul aria-label="What was understood" className="flex flex-wrap items-center gap-1.5">
        <li>
          <Chip hue="green">
            <LineIcon name="calendar" size={14} inherit />
            Event
          </Chip>
        </li>
        {forPeople.map((person) => (
          <li key={person.id}>
            <Chip hue={person.hue} onClick={() => select(parse.spans.find((s) => s.kind === 'for' && s.text.toLowerCase() === person.name.toLowerCase()))} label={`${person.name}, edit the words`}>
              <PersonChip person={person} size={16} />
            </Chip>
          </li>
        ))}
        {words.date ? (
          <li>
            <Chip hue="orange" onClick={() => select(dateSpans[0])} label={`${words.date}, edit the words`}>
              <LineIcon name="calendar" size={14} inherit />
              {words.date}
            </Chip>
          </li>
        ) : null}
        {words.time ? (
          <li>
            <Chip hue="orange" onClick={() => select(spanOf('time'))} label={`${words.time}, edit the words`}>
              <LineIcon name="hours" size={14} inherit />
              {words.time}
            </Chip>
          </li>
        ) : null}
        {parse.guests.map((guest) => (
          <li key={guest.email}>
            <Chip hue="blue" onClick={() => select(parse.spans.find((span) => span.kind === 'guest' && (span.text === guest.email || span.text === guest.name || guest.name.toLowerCase().startsWith(span.text.toLowerCase()))))} label={`Guest ${guest.name || guest.email}, edit the words`}>
              <LineIcon name="people" size={14} inherit />
              {guest.name || guest.email}
            </Chip>
          </li>
        ))}
        {parse.place ? (
          <li>
            <Chip hue="teal" onClick={() => select(placeSpan)} label={`${parse.place.text}, edit the words`}>
              <LineIcon name="places" size={14} inherit />
              {parse.place.text}
              {parse.place.ref ? ' · from Contacts' : ''}
            </Chip>
          </li>
        ) : null}
        <li>
          <Chip hue="gray" onClick={() => setCalendar(chosenCalendar === 'family' ? 'personal' : 'family')} label={`${calendarKindName(chosenCalendar)}, change`}>
            <LineIcon name="family" size={14} inherit />
            {calendarKindName(chosenCalendar)}
          </Chip>
        </li>
        {parse.warnings.includes('past-time') ? (
          <li className="text-[12.5px] text-[var(--ink-2)]">That time has passed today.</li>
        ) : null}
        {parse.start && parse.end && !parse.allDay ? (
          <li className="text-[12.5px] text-[var(--ink-2)]">{durationLabel(Number(parse.end.slice(11, 13)) * 60 + Number(parse.end.slice(14, 16)) - Number(parse.start.slice(11, 13)) * 60 - Number(parse.start.slice(14, 16)))}</li>
        ) : null}
      </ul>

      <p className="flex flex-wrap gap-x-3.5 gap-y-1 text-[12.5px] text-[var(--ink-2)]">
        <span><kbd className="rounded border border-[var(--line-2)] px-1 font-sans">↵</kbd> create</span>
        <span><kbd className="rounded border border-[var(--line-2)] px-1 font-sans">Tab</kbd> more details</span>
        <span><kbd className="rounded border border-[var(--line-2)] px-1 font-sans">Esc</kbd> cancel</span>
        <span className="ml-auto">Words stay editable; click a chip to change it</span>
      </p>
    </section>
  );
}
