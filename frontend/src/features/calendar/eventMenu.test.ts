/**
 * @file eventMenu.test.ts
 * @description The calendar's event menus as lists: a writable event (For with a check per person, the adults and kids plus anyone it is already for, Needs the car, both under "This event only" when it repeats, guests only when it has some, Delete that asks which when it repeats), a read-only or kid's event with Open alone, and a handoff of the care plan (Who does it with Ask for a helper, "I'll do it" only when it is not already mine, the plan item for adults only, Delete this day).
 * Used by: the test run.
 */
import { describe, expect, it, vi } from 'vitest';
import type { Instance } from '@/api/davTypes';
import type { Person } from '@/api/types';
import { eventMenu, THIS_EVENT_ONLY, type EventMenuActions, type EventMenuContext } from './eventMenu';

const person = (id: string, name: string, role: Person['role']): Person => ({ id, name, initial: name.charAt(0), hue: 'blue', role, admin: false, email: '', hasSignIn: true, birthDate: '', schoolGroup: '' });
const people = [person('j', 'Jelle', 'adult'), person('m', 'Mila', 'adult'), person('n', 'Nina', 'kid'), person('o', 'Oma', 'contact')];
const event = (over: Partial<Instance> = {}): Instance => ({
  key: 'k',
  object: 'o1',
  collection: 'c',
  recurrenceId: null,
  override: false,
  start: '2026-11-11T16:45:00+01:00',
  end: '2026-11-11T18:15:00+01:00',
  allDay: false,
  summary: 'Football',
  for: ['n'],
  car: false,
  lanes: ['n'],
  status: 'confirmed',
  transp: 'opaque',
  level: 'everything',
  hue: 'blue',
  readOnly: false,
  reminders: [],
  source: null,
  ...over,
});
const handoff = (over: Partial<Instance> = {}): Instance => event({ summary: 'Drop-off', handoff: 'drop', plan: { children: ['n'], legs: ['r:1:2026-11-11:drop'] }, for: [], ...over });
const actions = (): EventMenuActions => ({ open: vi.fn(), setFor: vi.fn(), setCar: vi.fn(), writeGuests: vi.fn(), duplicate: vi.fn(), copy: vi.fn(), remove: vi.fn(), assign: vi.fn(), openCareDay: vi.fn(), changeUsualWeek: vi.fn() });
const ctx = (over: Partial<EventMenuContext> = {}): EventMenuContext => ({ people, me: 'j', guests: 0, repeating: false, adult: true, actions: actions(), ...over });
const ids = (items: { id: string }[]) => items.map((i) => i.id);

describe('eventMenu: an event', () => {
  it('has Open, For, Needs the car, Duplicate and Delete, and no guests item without guests', () => {
    expect(ids(eventMenu(event(), ctx()))).toEqual(['open', 'for', 'car', 'copy', 'duplicate', 'delete']);
  });

  it('duplicates for a kid who may change the event too, and leaves it out for an event the care plan wrote', () => {
    const a = actions();
    eventMenu(event(), ctx({ adult: false, actions: a })).find((i) => i.id === 'duplicate')?.onClick();
    expect(a.duplicate).toHaveBeenCalledTimes(1);
    eventMenu(event(), ctx({ actions: a })).find((i) => i.id === 'copy')?.onClick();
    expect(a.copy).toHaveBeenCalledTimes(1);
    expect(ids(eventMenu(event({ plan: { children: ['n'], legs: [] } }), ctx()))).not.toContain('copy');
  });

  it('adds Write to the guests when it has guests', () => {
    expect(ids(eventMenu(event(), ctx({ guests: 2 })))).toEqual(['open', 'for', 'car', 'copy', 'duplicate', 'guests', 'delete']);
  });

  it('gives every item a line icon, the choice row and the submenus included', () => {
    const missing = (items: { id: string; line?: string; children?: { id: string; line?: string }[] }[]): string[] => items.flatMap((i) => [...(i.line ? [] : [i.id]), ...missing(i.children ?? [])]);
    expect(missing(eventMenu(event(), ctx({ guests: 1, repeating: true })))).toEqual([]);
    expect(missing(eventMenu(handoff(), ctx()))).toEqual([]);
  });

  it('checks the people it is for, keeps the menu open and toggles one person at a time', () => {
    const a = actions();
    const items = eventMenu(event({ for: ['n'] }), ctx({ actions: a }));
    const forItem = items.find((i) => i.id === 'for');
    expect(forItem?.choices).toMatchObject({ kind: 'avatar', multiple: true });
    expect((forItem?.choices?.options ?? []).map((c) => `${c.label}:${c.on}`)).toEqual(['Jelle:false', 'Mila:false', 'Nina:true']);
    expect(forItem?.choices?.options.map((c) => c.hue)).toEqual(['blue', 'blue', 'blue']);
    forItem?.choices?.onToggle('j');
    forItem?.choices?.onToggle('n');
    expect(a.setFor).toHaveBeenNthCalledWith(1, ['n', 'j']);
    expect(a.setFor).toHaveBeenNthCalledWith(2, []);
  });

  it('lists a helper or guest under For only when the event is already for them', () => {
    const forItem = eventMenu(event({ for: ['n', 'o'] }), ctx()).find((i) => i.id === 'for');
    expect((forItem?.choices?.options ?? []).map((c) => `${c.label}:${c.on}`)).toEqual(['Jelle:false', 'Mila:false', 'Nina:true', 'Oma:true']);
  });

  it('says that For and Needs the car change this event only when it repeats', () => {
    const repeating = eventMenu(event(), ctx({ repeating: true }));
    expect(repeating.find((i) => i.id === 'for')?.heading).toBe(THIS_EVENT_ONLY);
    expect(ids(repeating).slice(1, 3)).toEqual(['for', 'car']);
    expect(eventMenu(event(), ctx()).find((i) => i.id === 'for')?.heading).toBeUndefined();
  });

  it('checks Needs the car from the event and flips it', () => {
    const a = actions();
    const car = eventMenu(event({ car: true }), ctx({ actions: a })).find((i) => i.id === 'car');
    expect(car?.checked).toBe(true);
    car?.onClick();
    expect(a.setCar).toHaveBeenCalledWith(false);
  });

  it('asks which events when it repeats, and deletes the whole event when it does not', () => {
    const a = actions();
    const repeating = eventMenu(event(), ctx({ repeating: true, actions: a })).find((i) => i.id === 'delete');
    expect((repeating?.children ?? []).map((c) => c.label)).toEqual(['This event', 'This and following events', 'All events']);
    repeating?.children?.[0]?.onClick();
    expect(a.remove).toHaveBeenCalledWith('occurrence');
    const once = eventMenu(event(), ctx({ actions: a })).find((i) => i.id === 'delete');
    expect(once?.children).toBeUndefined();
    expect(once?.variant).toBe('danger');
    once?.onClick();
    expect(a.remove).toHaveBeenLastCalledWith('series');
  });

  it('is Open alone for an event a person may not change', () => {
    expect(ids(eventMenu(event({ readOnly: true }), ctx()))).toEqual(['open']);
  });
});

describe('eventMenu: a handoff', () => {
  it('has Open, Who does it, I will do it, the care day, the usual week and Delete this day', () => {
    expect(ids(eventMenu(handoff(), ctx()))).toEqual(['open', 'who', 'me', 'care-day', 'usual-week', 'delete']);
  });

  it('lists the adults and Ask for a helper, with the one doing it checked', () => {
    const who = eventMenu(handoff({ for: ['m'] }), ctx()).find((i) => i.id === 'who');
    expect(who?.choices).toMatchObject({ kind: 'avatar', multiple: false });
    expect((who?.choices?.options ?? []).map((c) => `${c.label}:${c.on}`)).toEqual(['Jelle:false', 'Mila:true', 'Ask Oma:false']);
  });

  it('leaves out "I will do it" when it is already mine, and the plan for a non-adult', () => {
    expect(ids(eventMenu(handoff({ for: ['j'] }), ctx()))).not.toContain('me');
    expect(ids(eventMenu(handoff(), ctx({ adult: false })))).not.toContain('usual-week');
  });

  it('assigns a helper through Ask and the caller through "I will do it"', () => {
    const a = actions();
    const items = eventMenu(handoff(), ctx({ actions: a }));
    items.find((i) => i.id === 'who')?.choices?.onToggle('o');
    items.find((i) => i.id === 'me')?.onClick();
    expect(a.assign).toHaveBeenNthCalledWith(1, people[3]);
    expect(a.assign).toHaveBeenNthCalledWith(2, people[0]);
  });

  it('is Open alone for a handoff a kid reads', () => {
    expect(ids(eventMenu(handoff({ readOnly: true }), ctx({ adult: false })))).toEqual(['open']);
  });
});
