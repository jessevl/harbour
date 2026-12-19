/**
 * @file homeLanes.test.ts
 * @description The family home page's words for the seed's Monday: Jelle "Deep work 09:00", Nina "Swimming 16:30 · M", Tim "School till 15:00", the dinner "Pasta pesto · Jelle".
 */
import { describe, expect, it } from 'vitest';
import type { HomePerson } from '@/api/homeApi';
import { dinnerWords, laneOf, questionLink } from './homeLanes';

const people = [{ id: 'j', initial: 'J', name: 'Jelle' }, { id: 'm', initial: 'M', name: 'Mila' }];
const where = { kind: 'home', label: 'Home', until: null } as const;
const entry = (next: HomePerson['next']): HomePerson => ({ user: 'x', where, next });

describe('laneOf', () => {
  it('words a timed item, an all-day place, a care block and a handoff', () => {
    expect(laneOf(entry({ start: '2026-11-09T09:00:00+01:00', summary: 'Deep work', allDay: false, with: null }), people)).toEqual({ what: 'Deep work', when: '09:00' });
    expect(laneOf(entry({ start: null, summary: 'Office', allDay: true, with: null }), people)).toEqual({ what: 'Office', when: 'all day' });
    expect(laneOf(entry({ start: null, summary: 'School', allDay: false, until: '15:00', with: null }), people)).toEqual({ what: 'School', when: 'till 15:00' });
    expect(laneOf(entry({ start: '2026-11-09T16:30:00+01:00', summary: 'Swimming', allDay: false, with: 'm' }), people)).toEqual({ what: 'Swimming', when: '16:30 · M' });
  });
  it('words a care block whose summary is empty, and a handoff on a block', () => {
    expect(laneOf({ user: 'x', where: { kind: 'place', label: 'School', until: '15:00' }, next: { start: null, summary: '', allDay: false, until: '15:00', with: null } }, people)).toEqual({ what: 'School', when: 'till 15:00' });
    expect(laneOf(entry({ start: null, summary: 'School', allDay: false, until: '15:00', with: 'j' }), people)).toEqual({ what: 'School', when: 'till 15:00 · J' });
  });
  it('leaves out a taker who is not in the household', () => {
    expect(laneOf(entry({ start: '2026-11-09T16:30:00+01:00', summary: 'Swimming', allDay: false, with: 'gone' }), people)).toEqual({ what: 'Swimming', when: '16:30' });
  });
  it('falls back to where the person is', () => {
    expect(laneOf(entry(null), people)).toEqual({ what: 'Home', when: '' });
  });
});

describe('dinnerWords', () => {
  const meal = { id: 'd', date: '2026-11-09', dish: 'Pasta pesto', cook: 'j', verb: 'cooks', anyone: false, noCooking: false, reason: '' } as const;
  it('puts the dish first and the cook after it', () => {
    expect(dinnerWords(meal, people)).toBe('Pasta pesto · Jelle');
    expect(dinnerWords({ ...meal, noCooking: true, reason: 'At Oma’s' }, people)).toBe('No cooking · At Oma’s');
    expect(dinnerWords(null, people)).toBeNull();
  });
});

describe('questionLink', () => {
  it('opens the day in the app', () => {
    expect(questionLink({ kind: 'dinner', text: 'x', date: '2026-11-14', action: 'plan-dinner' })).toEqual({ href: '/calendar?date=2026-11-14', label: 'Plan dinner' });
    expect(questionLink({ kind: 'care', text: 'x', date: '2026-11-11', action: 'open-care' }).href).toBe('/calendar?date=2026-11-11');
    expect(questionLink({ kind: 'care', text: 'x', action: 'other' }).href).toBe('/calendar');
    expect(questionLink({ kind: 'finding', text: 'x', thread: 't', action: 'open-mail' }).href).toBe('/mail');
  });
});
