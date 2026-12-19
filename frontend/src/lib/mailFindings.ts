/**
 * @file mailFindings.ts
 * @description What a finding row says ("Found in this mail", "Found in this thread"): its title, the line under it, the state it shows (offered, in the calendar, added, with Open for the event it made) and the actions it offers; and the thread's line for each event made from its mails. Findings are suggestions: nothing here writes anything, and an action is only offered while it can work (Add to Drift needs a Drift address).
 * Used by: the finding card, the phone's mail sheet and the thread's event lines.
 */
import type { Finding, FindingKind, FoundIcsEvent, MailEvent, ThreadDetail } from '@/api/mailTypes';
import { addDays, clock, dayLabel } from './calendarDates';
import { eventHref } from './calendarSearch';

/** `tentative` and `declined` are the Maybe and Decline of an invitation; `accept` is Accept (or Remove from calendar for a cancellation). */
export type FindingAction = 'accept' | 'tentative' | 'declined' | 'drift' | 'dismiss';

/** Which drawing a row wears: the kind, or the car for an update that needs one and the handover for a pick-up or drop-off. */
export type FindingGlyph = FindingKind | 'car' | 'pickup';

/** One event of a calendar file in the pick list: what it says and whether it starts ticked (an event already in the calendar does not). */
export interface IcsPick {
  uid: string;
  title: string;
  /** "Wed 24 Nov, 19:30 to 21:00", a range of days for an all-day event, "every week" added for a repeat. */
  when: string;
  location: string;
  known: boolean;
  checked: boolean;
}

export interface FindingRow {
  id: string;
  kind: FindingKind;
  glyph: FindingGlyph;
  title: string;
  sub: string;
  /** `done` is the label shown in place of the buttons: "In the calendar", "Added to the calendar". */
  done: string | null;
  /** Add to Drift was used: "Copied for Drift". */
  copied: boolean;
  /** An accepted finding can be undone within 24 hours. */
  canUndo: boolean;
  /** An added finding whose event the person sees links to it: Open, beside Undo. */
  open: string | null;
  /** A calendar file's events, while it is offered: the card shows the pick list. */
  ics: IcsPick[] | null;
  actions: Array<{ id: FindingAction; label: string; primary: boolean; enabled: boolean }>;
  evidence: string;
}

export interface FindingContext {
  people: ReadonlyArray<{ id: string; name: string }>;
  findings: readonly Finding[];
  /** The person has a Drift address: only then is Add to Drift offered. */
  drift: boolean;
  /** The events made from the thread's mails (the thread's `events`): an added finding opens the one it made. */
  events?: readonly MailEvent[];
}

function names(ids: readonly string[], ctx: FindingContext): string {
  const found = ids.flatMap((id) => ctx.people.find((p) => p.id === id)?.name ?? []);
  return found.length <= 2 ? found.join(' and ') : `${found.slice(0, -1).join(', ')} and ${found[found.length - 1] ?? ''}`;
}

/** "Fri 13 Nov, 09:00 to 14:30", or the day alone for an all-day event. */
function when(event: NonNullable<Finding['event']>): string {
  if (!event.start) return '';
  const day = dayLabel(event.start.dateTime.slice(0, 10));
  if (event.allDay) return day;
  const end = event.end ? ` to ${clock(event.end.dateTime)}` : '';
  return `${day}, ${clock(event.start.dateTime)}${end}`;
}

function eventRow(f: Finding, ctx: FindingContext): Pick<FindingRow, 'title' | 'sub' | 'actions'> {
  const event = f.event;
  const accept = (label: string) => [{ id: 'accept' as const, label, primary: true, enabled: true }];
  if (!event) return { title: 'An event', sub: '', actions: accept('Add to calendar') };
  const day = event.start ? dayLabel(event.start.dateTime.slice(0, 10)) : '';
  const time = event.start && !event.allDay ? clock(event.start.dateTime) : '';
  const forWho = names(event.for, ctx);
  const changes = f.match?.changes ?? {};
  if (f.match && 'car' in changes) {
    return {
      title: changes.car ? `Needs the car on ${day}` : `Does not need the car on ${day}`,
      sub: `${event.summary}${time ? ` ${time}` : ''}${forWho ? ` · for ${forWho}` : ''}`,
      actions: accept('Update'),
    };
  }
  if (event.role) {
    const word = event.role === 'pickup' ? 'Pick-up' : 'Drop-off';
    return { title: `${word}${forWho ? ` ${forWho}` : ''}${time ? ` · ${time}` : ''}`, sub: day, actions: accept('Add to calendar') };
  }
  const parts = [event.location, `family calendar${forWho ? `, for ${forWho}` : ''}`, event.arriveBy ? `be there by ${event.arriveBy}` : ''].filter(Boolean);
  const drift = ctx.drift ? [{ id: 'drift' as const, label: 'Add to Drift', primary: false, enabled: true }] : [];
  return { title: `${event.summary} · ${when(event)}`, sub: parts.join(' · '), actions: [...accept('Add to calendar'), ...drift] };
}

function inviteRow(f: Finding): Pick<FindingRow, 'title' | 'sub' | 'actions'> {
  const i = f.invite;
  const what = i?.event ? `${i.event.summary} · ${when(i.event)}` : 'An invitation';
  const cancel = i?.method === 'CANCEL';
  const actions: FindingRow['actions'] = cancel
    ? [{ id: 'accept', label: 'Remove from calendar', primary: true, enabled: true }]
    : [
        { id: 'accept', label: 'Accept', primary: true, enabled: true },
        { id: 'tentative', label: 'Maybe', primary: false, enabled: true },
        { id: 'declined', label: 'Decline', primary: false, enabled: true },
      ];
  return { title: cancel ? `Cancelled: ${what}` : `Invitation: ${what}`, sub: i?.organizer.name || i?.organizer.address || '', actions };
}

/** "Wed 24 Nov, 19:30 to 21:00"; an all-day event gives its day, or "Sat 19 Dec to Sun 3 Jan" (the file's end day is exclusive). */
function icsWhen(e: FoundIcsEvent): string {
  const first = dayLabel(e.start.slice(0, 10));
  const repeat = e.rrule ? ', repeats' : '';
  if (e.allDay) {
    const last = e.end ? addDays(e.end.slice(0, 10), -1) : e.start.slice(0, 10);
    return `${last === e.start.slice(0, 10) ? first : `${first} to ${dayLabel(last)}`}${repeat}`;
  }
  const end = e.end ? ` to ${e.end.slice(0, 10) === e.start.slice(0, 10) ? clock(e.end) : `${dayLabel(e.end.slice(0, 10))} ${clock(e.end)}`}` : '';
  return `${first}, ${clock(e.start)}${end}${repeat}`;
}

/** The pick list of a calendar-file finding: the events in the file's order (by start), those already stored unticked. */
export function icsPicks(f: Finding): IcsPick[] {
  return icsPicksOf(f.ics?.events ?? []);
}

/** The pick rows of a calendar file's events (the mail's finding, the calendar's import): those already stored unticked, and all of them with `ticked: false`. */
export function icsPicksOf(events: readonly FoundIcsEvent[], ticked = true): IcsPick[] {
  return events.map((e) => ({ uid: e.uid, title: e.summary || 'An event', when: icsWhen(e), location: e.location, known: e.known, checked: ticked && !e.known }));
}

function icsRow(f: Finding): Pick<FindingRow, 'title' | 'sub' | 'actions'> {
  const n = f.ics?.events.length ?? 0;
  const what = n === 1 ? '1 event' : `${n} events`;
  return { title: `${f.ics?.name || 'Calendar file'} · ${what}`, sub: 'Pick the ones to add.', actions: [] };
}

/** What the card says of an answered invitation: the answer itself ("Accepted", "Maybe", "Declined"); "Replied" only for one answered before the answer was kept. */
function answeredWord(answer: string | undefined): string {
  return answer === 'accepted' ? 'Accepted' : answer === 'tentative' ? 'Maybe' : answer === 'declined' ? 'Declined' : 'Replied';
}

function acceptedWord(f: Finding): string {
  if (f.kind === 'ics') {
    const n = f.result?.objects.length ?? 0;
    return n === 1 ? 'Added 1 event to the calendar' : `Added ${n} events to the calendar`;
  }
  if (f.kind === 'invite') return f.invite?.method === 'CANCEL' ? 'Removed from the calendar' : answeredWord(f.result?.answer);
  if (f.match && 'car' in f.match.changes) return 'Updated';
  return 'Added to the calendar';
}

/** The row of one finding. Dismissed and superseded ones are not shown (the server leaves them out of the rollup). */
export function findingRow(f: Finding, ctx: FindingContext): FindingRow {
  const body = f.kind === 'event' ? eventRow(f, ctx) : f.kind === 'ics' ? icsRow(f) : inviteRow(f);
  const known = f.state === 'known';
  const accepted = f.state === 'accepted';
  const copied = f.drift !== null;
  return {
    id: f.id,
    kind: f.kind,
    glyph: f.kind === 'event' ? (f.match && 'car' in f.match.changes ? 'car' : f.event?.role ? 'pickup' : 'event') : f.kind,
    title: body.title,
    sub: body.sub,
    done: known ? 'In the calendar' : accepted ? acceptedWord(f) : null,
    copied,
    canUndo: accepted && f.result !== null,
    open: accepted ? openOf(f, ctx) : null,
    ics: f.kind === 'ics' && f.state === 'offered' ? icsPicks(f) : null,
    actions: f.state === 'offered' ? body.actions.filter((a) => !(a.id === 'drift' && copied)) : [],
    evidence: f.evidence,
  };
}

function openOf(f: Finding, ctx: FindingContext): string | null {
  const made = f.result?.objects.map((o) => o.id) ?? [];
  const event = ctx.events?.find((e) => made.includes(e.object));
  return event ? eventHref(event) : null;
}

/** A thread's line for an event made from its mails: "In the calendar: Swimming lesson, Tue 10 Nov 15:00", the day alone for an all-day event. */
export function eventLine(event: MailEvent): string {
  const day = dayLabel(event.start.slice(0, 10));
  return `In the calendar: ${event.title || 'An event'}, ${event.allDay ? day : `${day} ${clock(event.start)}`}`;
}

const KIND_ORDER: Record<FindingKind, number> = { event: 0, invite: 1, ics: 2 };

/** The findings a thread card lists: those still of interest, an event before an invitation; the server's order holds within a kind, since findings made together share a time. */
export function visibleFindings(findings: readonly Finding[]): Finding[] {
  return findings.filter((f) => f.state === 'offered' || f.state === 'known' || f.state === 'accepted').sort((a, b) => KIND_ORDER[a.kind] - KIND_ORDER[b.kind]);
}


/** What the phone's fold under the sender line says ("1 found in this mail", "In the calendar"); empty when there is nothing to fold, and then the mailbox goes on the sender's line. */
export function foldParts(detail: Pick<ThreadDetail, 'findings' | 'events'>, scope: 'mail' | 'thread'): string[] {
  const found = visibleFindings(detail.findings);
  return [found.length > 0 ? `${found.length} found in this ${scope}` : '', detail.events.length > 0 ? 'In the calendar' : ''].filter(Boolean);
}
