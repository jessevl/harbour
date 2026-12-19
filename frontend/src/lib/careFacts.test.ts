/**
 * @file careFacts.test.ts
 * @description The facts of a sick-day option in the seed's words.
 * Used by: the test run.
 */
import { describe, expect, it } from 'vitest';
import type { Person } from '@/api/types';
import { peopleById } from '@/ui/care/careWords';
import { factWords } from './careFacts';

const person = (id: string, name: string, role: Person['role']): Person => ({ id, name, initial: name[0] ?? '', hue: 'gray', role, admin: false, email: '', hasSignIn: false, birthDate: '', schoolGroup: '' });
const people = peopleById([person('j', 'Jelle', 'adult')]);
const study = { date: '2026-11-20' };

describe('the facts of a sick-day option', () => {
  it('words each fact', () => {
    expect(factWords({ kind: 'free', weekdayAllMonth: true }, study, people)).toBe('Free on Fridays this month');
    expect(factWords({ kind: 'where', values: ['helper-theirs', 'helper-ours'] }, study, people)).toBe('At theirs or ours');
    expect(factWords({ kind: 'drop', by: 'j', time: '08:30' }, study, people)).toBe('Jelle drops off 08:30');
    expect(factWords({ kind: 'hours', from: '08:00', to: '18:00' }, study, people)).toBe('08:00 to 18:00');
    expect(factWords({ kind: 'meetings', count: 2, starts: ['10:00', '14:00'] }, study, people)).toBe('2 meetings: 10:00, 14:00');
    expect(factWords({ kind: 'home-day' }, study, people)).toBe('Work from home');
    expect(factWords({ kind: 'free-until', time: '12:30' }, null, people)).toBe('Free until 12:30');
    expect(factWords({ kind: 'office' }, null, people)).toBe('At the office');
    expect(factWords({ kind: 'surprise' }, null, people)).toBe('');
  });
});
