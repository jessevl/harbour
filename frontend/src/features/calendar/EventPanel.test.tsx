/**
 * @file EventPanel.test.tsx
 * @description The event panel's origin line, one test per kind of source: your calendar, the Family calendar, someone else's, a connected work calendar, a mail the viewer reads (a link to its thread) and one they do not (no link), and the care plan; it sits in the same place, after the times. Also free and busy: Mila's work meeting, seen only as busy, shows as "Busy" for an event for Jelle and Mila on Tuesday; and a second event that needs the car at the same time says who else needs it. A drop-off or pick-up of the care plan has its times and who does it (adults, and helpers who are asked for its legs), and no day, scope or place. Delete happens at once with Undo, as in the menu; with guests it asks first whether to tell them. The read-only panel says an overnight event's end day, a multi-day all-day event's days, and for whom a personal event for nobody is. A video call's Join follows the notes as they are typed and the provider's conference link of the object.
 */
import type { AnchorHTMLAttributes } from 'react';
import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { buildH3Range, h3Collections, H3_DEFAULT_PEOPLE } from '@/api/fixtures/h3Week';
import type { CalCollection, CalObject, Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { useCalendarStore } from '@/stores/calendarStore';
import { askHandoff } from '@/api/helperApi';
import { queueDelete, queuePatch, queueRestore } from '@/sync/dav/operations';
import { useToastStore } from '@frameer/components';
import { useConfirmStore } from '@frameer/stores/confirmStore';
import { EventPanel } from './EventPanel';

vi.mock('@/sync/dav/operations', () => ({ queuePatch: vi.fn(async () => undefined), queueDelete: vi.fn(async () => ({ scope: 'series' })), queueRestore: vi.fn(async () => undefined) }));
vi.mock('@/sync/dav/windows', () => ({ loadWindow: vi.fn(async () => ({ answer: { instances: [] } })) }));
vi.mock('@/api/helperApi', () => ({ askHandoff: vi.fn(async () => undefined) }));
vi.mock('@/api/contactsApi', () => ({
  getFamilyCards: vi.fn(async () => [
    { id: 'c1', book: 'b', folder: '', href: 'eva.vcf', uid: 'urn:uuid:5F0B6C1E-0000-4000-8000-00000000D002', etag: '', version: '4.0', homes: [], updated: '', kind: 'individual', name: { full: 'Eva Smit' } },
    { id: 'c2', book: 'b', folder: '', href: 'rie.vcf', uid: 'urn:uuid:5f0b6c1e-0000-4000-8000-00000000c007', etag: '', version: '4.0', homes: [], updated: '', kind: 'individual', name: { full: 'Oma Rie' }, emails: [{ value: 'oma@verbeek.example' }] },
  ]),
}));
vi.mock('@frameer/shell/AppLink', () => ({ AppLink: (props: AnchorHTMLAttributes<HTMLAnchorElement> & { href: string }) => <a {...props} /> }));

registerHarbourIcons();
const ids = H3_DEFAULT_PEOPLE;
const week = buildH3Range(ids);
const collections = h3Collections(ids);
const person = (id: string, name: string, role: Person['role'] = 'adult'): Person => ({ id, name, initial: name.slice(0, 1), hue: 'blue', role, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const people = [person(ids.jelle, 'Jelle'), person(ids.mila, 'Mila'), person(ids.nina, 'Nina', 'kid'), person(ids.tim, 'Tim', 'kid')];
const family = collections.find((c) => c.family && c.computed === '') as CalCollection;
const deepWork = week.instances.find((i) => i.summary === 'Deep work') as Instance;

/** An event on Tuesday 10 November, 09:00 to 10:00 on the Family calendar unless said otherwise. */
const at = (key: string, from: string, to: string, over: Partial<Instance> = {}): Instance => ({
  ...deepWork,
  key,
  object: key,
  collection: family.id,
  start: `2026-11-10T${from}:00+01:00`,
  end: `2026-11-10T${to}:00+01:00`,
  for: [],
  lanes: [ids.jelle, ids.mila, ids.nina, ids.tim],
  car: false,
  readOnly: false,
  source: null,
  ...over,
});

function panel(instance: Instance, collection: CalCollection | undefined, others: Instance[] = []) {
  useCalendarStore.setState({ answer: { ...week, from: '2026-11-09', to: '2026-11-16', instances: [instance, ...others], objects: [] }, collections, tz: 'Europe/Amsterdam' });
  render(<EventPanel instance={instance} object={undefined} people={people} collection={collection} tz="Europe/Amsterdam" changedElsewhere={false} onClose={vi.fn()} />);
  return screen.getByTestId('origin-line');
}

beforeEach(() => {
  document.body.innerHTML = '';
});

describe('who an event is for', () => {
  it('is right under the title and the day and times, above the place and the notes, so it needs no scrolling', () => {
    panel(at('fo', '09:00', '10:00', { for: [ids.tim] }), family);
    const forRow = screen.getByText('For');
    const place = screen.getByLabelText('Place');
    expect(forRow.compareDocumentPosition(place) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(screen.getByRole('button', { name: /Day.*Tue 10 Nov/ }).compareDocumentPosition(forRow) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });
});

describe('the origin line', () => {
  it('says "Your calendar" for your own event', () => {
    expect(panel(deepWork, collections.find((c) => c.id === deepWork.collection))).toHaveTextContent('Your calendar');
  });

  it('says "Family calendar" for the family’s, directly under the title', () => {
    const line = panel(at('f', '09:00', '10:00', { readOnly: true }), family);
    expect(line).toHaveTextContent('Family calendar');
    // The same place every time: right after the title, before the day and times.
    expect(line.previousElementSibling?.textContent).toBe('Deep work');
    expect(line.nextElementSibling?.textContent).toMatch(/Tue 10 Nov · 09:00 to 10:00/);
  });

  it('is under the title of a writable event too, above its day and times', () => {
    const line = panel(at('w', '09:00', '10:00'), family);
    expect((line.previousElementSibling as HTMLInputElement).value).toBe('Deep work');
    expect(line.nextElementSibling).toContainElement(screen.getByRole('button', { name: /Day.*Tue 10 Nov/ }));
  });

  it('shows an event that ends after midnight with an end day and time, not a time range', () => {
    panel(at('n', '22:00', '23:00', { end: '2026-11-11T01:00:00+01:00' }), family);
    expect(screen.getByRole('group', { name: 'Starts' })).toBeInTheDocument();
    expect(screen.getByRole('group', { name: 'Ends' })).toBeInTheDocument();
  });

  it('names someone else’s calendar', () => {
    const mila: CalCollection = { ...family, id: 'mila', family: false, owner: ids.mila, origin: 'Mila’s calendar · read-only', readOnly: true };
    expect(panel(at('m', '09:00', '10:00', { collection: 'mila', readOnly: true, level: 'titles' }), mila)).toHaveTextContent('Mila’s calendar · read-only');
  });

  it('names a connected work calendar and that it is read-only', () => {
    const work: CalCollection = { ...family, id: 'work', family: false, owner: ids.jelle, source: 'ics', work: true, readOnly: true, origin: 'Outlook (work) · read-only' };
    expect(panel(at('w', '09:00', '10:00', { collection: 'work', readOnly: true }), work)).toHaveTextContent('Outlook (work) · read-only');
  });

  it('links a mail the viewer reads to its thread', () => {
    const line = panel(at('s', '09:00', '10:00', { source: { messageId: '<m>', thread: 'thr1', label: 'From a mail from De Berkhof' } }), family);
    const link = within(line).getByRole('link', { name: 'From a mail from De Berkhof' });
    expect(link.getAttribute('href')).toContain('thr1');
  });

  it('names the sender without a link for someone who does not read the mail', () => {
    const line = panel(at('s', '09:00', '10:00', { source: { messageId: '<m>', thread: '', label: 'From a mail from De Berkhof' } }), family);
    expect(line).toHaveTextContent('From a mail from De Berkhof');
    expect(within(line).queryByRole('link')).toBeNull();
  });

  it('names the child whose care plan wrote the event', () => {
    expect(panel(at('p', '08:25', '08:40', { plan: { children: [ids.nina] } }), family)).toHaveTextContent('From Nina’s care plan');
  });
});

describe('free and busy and the car', () => {
  it('shows Mila’s work meeting as busy for an event for Jelle and Mila on Tuesday', () => {
    const work: CalCollection = { ...family, id: 'mila-work', family: false, owner: ids.mila, work: true, level: 'busy', readOnly: true };
    const meeting = at('meeting', '09:00', '10:30', { collection: 'mila-work', summary: 'Busy', level: 'busy', lanes: [ids.mila], readOnly: true });
    const event = at('plan', '10:00', '11:00', { for: [ids.jelle, ids.mila], lanes: [ids.jelle, ids.mila] });
    useCalendarStore.setState({ answer: { ...week, instances: [event, meeting], objects: [] }, collections: [...collections, work], tz: 'Europe/Amsterdam' });
    render(<EventPanel instance={event} object={undefined} people={people} collection={family} tz="Europe/Amsterdam" changedElsewhere={false} onClose={vi.fn()} />);
    fireEvent.click(screen.getByRole('button', { name: /^More/ }));
    const section = screen.getByRole('region', { name: 'Free and busy' });
    const mila = section.querySelector(`[data-person="${ids.mila}"]`) as HTMLElement;
    expect(within(mila).getByTestId('busy-words')).toHaveTextContent('Busy 09:00–10:30 · Busy');
    expect(within(section.querySelector(`[data-person="${ids.jelle}"]`) as HTMLElement).getByTestId('busy-words')).toHaveTextContent('Free');
  });

  it('says who else needs the car at the same time', () => {
    const first = at('first', '08:30', '10:00', { car: true, for: [ids.mila], lanes: [ids.mila] });
    const second = at('second', '09:00', '09:30', { car: true, for: [ids.jelle], lanes: [ids.jelle] });
    panel(second, family, [first]);
    expect(screen.getByTestId('car-clash-note')).toHaveTextContent('Mila also needs the car 08:30–10:00');
  });
});

describe('a drop-off or pick-up of the care plan', () => {
  const oma = person('0ma000000000001', 'Oma Rie', 'contact');
  const pick = at('pick', '17:30', '17:45', { summary: 'Pick up Nina and Tim', for: [ids.jelle], handoff: 'pick', plan: { children: [ids.nina, ids.tim], legs: ['r:a:2026-11-10:pick', 'r:b:2026-11-10:pick'] } });

  it('has its times that day and who does it, no day, scope or place, and asks a helper for its legs', () => {
    useCalendarStore.setState({ answer: { ...week, from: '2026-11-09', to: '2026-11-16', instances: [pick], objects: [] }, collections, tz: 'Europe/Amsterdam' });
    render(<EventPanel instance={pick} object={undefined} people={[...people, oma]} collection={family} tz="Europe/Amsterdam" changedElsewhere={false} onClose={vi.fn()} />);
    expect(screen.queryByRole('group', { name: 'Changes apply to' })).toBeNull();
    expect(screen.queryByLabelText('Day')).toBeNull();
    expect(screen.queryByLabelText('Place')).toBeNull();
    const who = screen.getByRole('group', { name: 'Who does it' });
    expect(within(who).getByRole('button', { name: 'Jelle' })).toHaveAttribute('aria-pressed', 'true');
    expect(within(who).queryByRole('button', { name: 'Nina' })).toBeNull();
    within(who).getByRole('button', { name: 'Ask Oma Rie' }).click();
    expect(vi.mocked(askHandoff)).toHaveBeenCalledWith(['0ma000000000001'], ['r:a:2026-11-10:pick', 'r:b:2026-11-10:pick']);
  });
});

describe('choosing a contact of the Family book for a pick-up', () => {
  const oma = person('5f0b6c1e-0000-4000-8000-00000000c007', 'Oma Rie', 'contact');
  const pick = at('pick', '17:30', '17:45', { summary: 'Pick up Nina and Tim', for: [ids.jelle], handoff: 'pick', plan: { children: [ids.nina, ids.tim], legs: ['r:a:2026-11-10:pick'] } });

  it('offers Someone else, asks the chosen card by its care id, and says a contact with no address is not mailed', async () => {
    vi.mocked(askHandoff).mockClear();
    useCalendarStore.setState({ answer: { ...week, from: '2026-11-09', to: '2026-11-16', instances: [pick], objects: [] }, collections, tz: 'Europe/Amsterdam' });
    render(<EventPanel instance={pick} object={undefined} people={[...people, oma]} collection={family} tz="Europe/Amsterdam" changedElsewhere={false} onClose={vi.fn()} />);
    const who = screen.getByRole('group', { name: 'Who does it' });
    within(who).getByRole('button', { name: 'Someone else…' }).click();
    const picker = await screen.findByRole('group', { name: 'Choose a contact' });
    expect(within(picker).queryByRole('button', { name: /Oma Rie/ })).not.toBeInTheDocument(); // Oma already holds care: she is a button above
    within(picker).getByRole('button', { name: /Eva Smit/ }).click();
    await waitFor(() => expect(vi.mocked(askHandoff)).toHaveBeenCalledWith(['5f0b6c1e-0000-4000-8000-00000000d002'], ['r:a:2026-11-10:pick']));
    expect(await screen.findByTestId('handoff-not-mailed')).toHaveTextContent('Eva Smit has no e-mail address in the Family book');
  });
});

describe('all-day and timed both ways', () => {
  it('puts the day on its own row, over both time fields, with the time below', () => {
    panel(at('t', '09:00', '10:00'), family);
    const day = screen.getByTestId('prop-day');
    const time = screen.getByTestId('prop-time');
    expect(within(day).getByRole('button', { name: /Day.*Tue 10 Nov/ })).toBeInTheDocument();
    expect(within(time).getByRole('combobox', { name: 'From' })).toHaveValue('09:00');
    expect(within(time).getByRole('combobox', { name: 'To' })).toHaveValue('10:00');
    expect(day.compareDocumentPosition(time) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  });

  it('removes the time, which makes the event all-day: a DATE start and the next day’s DATE end', async () => {
    vi.mocked(queuePatch).mockClear();
    panel(at('r', '09:00', '10:00'), family);
    fireEvent.click(screen.getByRole('button', { name: 'Remove time' }));
    await waitFor(() => expect(queuePatch).toHaveBeenCalled());
    expect(vi.mocked(queuePatch).mock.calls[0]?.[1]).toMatchObject({ to: { start: { date: '2026-11-10' }, end: { date: '2026-11-11' } } });
    // The panel shows the all-day event at once, with the chip to bring a time back.
    expect(screen.getByRole('button', { name: 'Add time' })).toBeInTheDocument();
    expect(screen.queryByTestId('prop-time')).toBeNull();
  });

  it('shows an all-day event with its day and an Add time chip, which brings a time back', async () => {
    vi.mocked(queuePatch).mockClear();
    const allDay = at('a', '00:00', '00:00', { allDay: true, end: '2026-11-11T00:00:00+01:00' });
    panel(allDay, family);
    expect(screen.getByRole('button', { name: /Day.*Tue 10 Nov/ })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Remove time' })).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'Add time' }));
    await waitFor(() => expect(queuePatch).toHaveBeenCalled());
    const to = (vi.mocked(queuePatch).mock.calls[0]?.[1] as { to: { start: { dateTime: string; tzid: string }; end: { dateTime: string } } }).to;
    expect(to.start.dateTime.slice(0, 11)).toBe('2026-11-10T');
    expect(to.start.tzid).toBe('Europe/Amsterdam');
    expect(to.end.dateTime.slice(0, 11)).toBe('2026-11-10T');
    expect(screen.getByTestId('prop-time')).toBeInTheDocument();
  });

  it('says how to add a guest', () => {
    panel(at('g', '09:00', '10:00'), family);
    expect(screen.getByPlaceholderText('Add a guest')).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: 'Guests' })).toBeInTheDocument();
  });
});

describe('the repeat and the links', () => {
  const football = week.instances.find((i) => i.summary === 'Football' && i.recurrenceId !== null) as Instance;
  const footballObject = week.objects.find((o) => o.id === football.object);

  function repeating() {
    useCalendarStore.setState({ answer: { ...week }, collections, tz: 'Europe/Amsterdam' });
    render(<EventPanel instance={football} object={footballObject} people={people} collection={collections.find((c) => c.id === football.collection)} tz="Europe/Amsterdam" changedElsewhere={false} onClose={vi.fn()} />);
  }

  it('shows the repeat in words for one occurrence and offers the field for all events', async () => {
    vi.mocked(queuePatch).mockClear();
    repeating();
    fireEvent.click(screen.getByRole('button', { name: /^More/ }));
    expect(screen.getByTestId('repeat-words')).toHaveTextContent('Every Wednesday');
    expect(screen.queryByTestId('repeat-field')).toBeNull();
    fireEvent.click(screen.getByRole('button', { name: 'All events' }));
    expect(screen.getByTestId('repeat-field')).toBeInTheDocument();
    fireEvent.change(screen.getByLabelText('Repeat every'), { target: { value: '2' } });
    await waitFor(() => expect(queuePatch).toHaveBeenCalled());
    const body = vi.mocked(queuePatch).mock.calls[0]?.[1] as { scope: string; to: { rrule: string }; started: { rrule: string } };
    expect(body.scope).toBe('series');
    expect(body.to.rrule).toBe('FREQ=WEEKLY;INTERVAL=2;BYDAY=WE');
    expect(body.started.rrule).toBe('FREQ=WEEKLY;BYDAY=WE');
  });

  it('writes the rule for this and following with the occurrence it starts at', async () => {
    vi.mocked(queuePatch).mockClear();
    repeating();
    fireEvent.click(screen.getByRole('button', { name: /^More/ }));
    fireEvent.click(screen.getByRole('button', { name: 'This and following' }));
    fireEvent.change(screen.getByLabelText('Repeat every'), { target: { value: '3' } });
    await waitFor(() => expect(queuePatch).toHaveBeenCalled());
    const body = vi.mocked(queuePatch).mock.calls[0]?.[1] as { scope: string; recurrenceId: string; to: { rrule: string } };
    expect(body.scope).toBe('following');
    expect(body.recurrenceId).toBe(football.recurrenceId);
    expect(body.to.rrule).toBe('FREQ=WEEKLY;INTERVAL=3;BYDAY=WE');
  });

  it('opens the place on a map as a plain link', () => {
    panel(at('p1', '09:00', '10:00', { location: 'Sportpark Zuid, Amsterdam' }), family);
    const link = screen.getByTestId('place-link');
    expect(link).toHaveAttribute('href', 'https://www.openstreetmap.org/search?query=Sportpark%20Zuid%2C%20Amsterdam');
    expect(link).toHaveAttribute('target', '_blank');
    expect(link).toHaveAttribute('rel', 'noopener noreferrer');
  });

  it('makes the place of a read-only event the link', () => {
    panel(at('p2', '09:00', '10:00', { location: 'Sportpark Zuid', readOnly: true }), family);
    expect(screen.getByRole('link', { name: 'Sportpark Zuid, open in maps' })).toHaveAttribute('href', expect.stringContaining('openstreetmap.org'));
  });
});

describe('the reminders', () => {
  const object = (reminders: Array<{ id: string; trigger: string; related: 'start' | 'end' }>): CalObject => ({
    id: 'rem',
    collection: family.id,
    href: 'rem.ics',
    uid: 'rem',
    etag: 'e',
    level: 'everything',
    readOnly: false,
    updated: '',
    master: { summary: 'Deep work', reminders },
    overrides: [],
  });
  const show = (reminders: Array<{ id: string; trigger: string; related: 'start' | 'end' }>) => {
    const instance = at('rem', '09:00', '10:00', { object: 'rem' });
    useCalendarStore.setState({ answer: { ...week, from: '2026-11-09', to: '2026-11-16', instances: [instance], objects: [] }, collections, tz: 'Europe/Amsterdam' });
    render(<EventPanel instance={instance} object={object(reminders)} people={people} collection={family} tz="Europe/Amsterdam" changedElsewhere={false} onClose={vi.fn()} />);
  };

  it('lists the reminders of the event and adds one, keeping the others as they were', async () => {
    vi.mocked(queuePatch).mockClear();
    show([{ id: 'phone', trigger: '-PT10M', related: 'start' }]);
    expect(screen.getByRole('combobox', { name: 'Reminder 1' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Add a reminder' }));
    await waitFor(() => expect(queuePatch).toHaveBeenCalled());
    const body = vi.mocked(queuePatch).mock.calls[0]?.[1] as { to: { reminders: Array<{ id: string; trigger: string }> }; started: { reminders: unknown } };
    expect(body.to.reminders).toHaveLength(2);
    expect(body.to.reminders[0]).toEqual({ id: 'phone', trigger: '-PT10M', related: 'start' });
    expect(body.started.reminders).toEqual([{ id: 'phone', trigger: '-PT10M', related: 'start' }]);
  });

  it('removes the last one', async () => {
    vi.mocked(queuePatch).mockClear();
    show([{ id: 'phone', trigger: '-PT10M', related: 'start' }]);
    fireEvent.click(screen.getByRole('button', { name: 'Remove reminder 1' }));
    await waitFor(() => expect(queuePatch).toHaveBeenCalled());
    expect(vi.mocked(queuePatch).mock.calls[0]?.[1]).toMatchObject({ to: { reminders: [] } });
  });
});

describe('Delete in the panel', () => {
  it('deletes at once with an Undo toast, which queues the restore', async () => {
    vi.mocked(queueDelete).mockClear();
    vi.mocked(queueRestore).mockClear();
    useToastStore.setState({ toasts: [] });
    const onClose = vi.fn();
    const instance = at('d', '09:00', '10:00');
    useCalendarStore.setState({ answer: { ...week, from: '2026-11-09', to: '2026-11-16', instances: [instance], objects: [] }, collections, tz: 'Europe/Amsterdam' });
    render(<EventPanel instance={instance} object={undefined} people={people} collection={family} tz="Europe/Amsterdam" changedElsewhere={false} onClose={onClose} />);
    fireEvent.click(screen.getByRole('button', { name: 'Delete event' }));
    expect(useConfirmStore.getState().isOpen).toBe(false);
    expect(queueDelete).toHaveBeenCalledWith('d', { scope: 'series' });
    expect(onClose).toHaveBeenCalled();
    await waitFor(() => expect(useToastStore.getState().toasts.at(-1)?.message).toBe('Deleted Deep work'));
    useToastStore.getState().toasts.at(-1)?.onUndo?.();
    expect(queueRestore).toHaveBeenCalledWith('d', { scope: 'series' });
  });

  it('asks an event with guests whether to tell them, and Undo then says they were told', async () => {
    vi.mocked(queueDelete).mockClear();
    useToastStore.setState({ toasts: [] });
    const instance = at('g', '09:00', '10:00');
    const object: CalObject = { id: 'g', collection: family.id, href: 'g.ics', uid: 'g', etag: '"1"', level: 'everything', readOnly: false, updated: '', overrides: [], master: { summary: 'Deep work', attendees: [{ email: 'wil@example.org' }] } };
    useCalendarStore.setState({ answer: { ...week, from: '2026-11-09', to: '2026-11-16', instances: [instance], objects: [object] }, collections, tz: 'Europe/Amsterdam' });
    render(<EventPanel instance={instance} object={object} people={people} collection={family} tz="Europe/Amsterdam" changedElsewhere={false} onClose={vi.fn()} />);
    fireEvent.click(screen.getByRole('button', { name: 'Delete event' }));
    expect(queueDelete).not.toHaveBeenCalled();
    fireEvent.click(within(screen.getByTestId('tell-guests')).getByRole('button', { name: 'Tell them and delete' }));
    expect(queueDelete).toHaveBeenCalledWith('g', { scope: 'series' });
    await waitFor(() => expect(useToastStore.getState().toasts.at(-1)?.message).toBe('Deleted Deep work'));
    useToastStore.getState().toasts.at(-1)?.onUndo?.();
    expect(useToastStore.getState().toasts.at(-1)?.message).toBe('Deep work is back. The guest was told it was cancelled; invite them again from the event if it goes ahead.');
  });
});

describe('the read-only panel', () => {
  it('says the end day of an event over midnight and the days of a multi-day all-day event', () => {
    panel(at('n', '22:00', '23:00', { end: '2026-11-11T06:00:00+01:00', readOnly: true }), family);
    expect(screen.getByText(/Tue 10 Nov 22:00 to Wed 11 Nov 06:00/)).toBeInTheDocument();
    document.body.innerHTML = '';
    panel(at('c', '00:00', '00:00', { allDay: true, end: '2026-11-13T00:00:00+01:00', readOnly: true }), family);
    expect(screen.getByText(/Tue 10 – Thu 12 Nov · all day/)).toBeInTheDocument();
  });

  it('names the owner of a personal event for nobody, not Everyone', () => {
    const mila: CalCollection = { ...family, id: 'mila', family: false, owner: ids.mila, readOnly: true };
    panel(at('m', '09:00', '10:00', { collection: 'mila', readOnly: true }), mila);
    expect(screen.getByText('Mila')).toBeInTheDocument();
    expect(screen.queryByText('Everyone')).toBeNull();
    document.body.innerHTML = '';
    panel(at('f', '09:00', '10:00', { readOnly: true }), family);
    expect(screen.getByText('Everyone')).toBeInTheDocument();
  });
});

describe('a video call (Join)', () => {
  it('finds the call in the notes as they are typed', () => {
    panel(at('vid', '09:00', '10:00'), family);
    expect(screen.queryByTestId('video-join')).toBeNull();
    fireEvent.change(screen.getByRole('textbox', { name: 'Notes' }), { target: { value: 'Call: https://meet.google.com/abc-defg-hij' } });
    const join = screen.getByRole('link', { name: 'Join the Meet call' });
    expect(join.getAttribute('href')).toBe('https://meet.google.com/abc-defg-hij');
    expect(join.getAttribute('target')).toBe('_blank');
  });

  it('uses the provider’s conference link of the object', () => {
    const instance = at('vid2', '09:00', '10:00', { readOnly: true });
    const object: CalObject = { id: 'vid2', collection: family.id, href: 'vid2.ics', uid: 'vid2', etag: 'e', level: 'everything', readOnly: true, updated: '', master: { summary: 'Sync' }, overrides: [], conference: 'https://teams.microsoft.com/l/meetup-join/x' };
    useCalendarStore.setState({ answer: { ...week, from: '2026-11-09', to: '2026-11-16', instances: [instance], objects: [] }, collections, tz: 'Europe/Amsterdam' });
    render(<EventPanel instance={instance} object={object} people={people} collection={family} tz="Europe/Amsterdam" changedElsewhere={false} onClose={vi.fn()} />);
    expect(screen.getByRole('link', { name: 'Join the Teams call' }).getAttribute('href')).toBe('https://teams.microsoft.com/l/meetup-join/x');
  });
});
