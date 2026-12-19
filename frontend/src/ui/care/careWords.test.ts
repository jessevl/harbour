/**
 * @file careWords.test.ts
 * @description The words of care: names joined, the kinds' labels with the helpers' names and the handoff sentences.
 * Used by: the test run.
 */
import { describe, expect, it } from 'vitest';
import type { Handoff } from '@/api/careTypes';
import type { Person } from '@/api/types';
import { handoffWords, joinNames, kindNames, kindWords, peopleById, shortName } from './careWords';

const person = (id: string, name: string, role: Person['role']): Person => ({ id, name, initial: name[0] ?? '', hue: 'gray', role, admin: false, email: '', hasSignIn: false, birthDate: '', schoolGroup: '' });
const people = peopleById([person('j', 'Jelle', 'adult'), person('n', 'Nina', 'kid'), person('s', 'Tim', 'kid'), person('r', 'Oma Rie', 'contact'), person('h', 'Opa Hans', 'contact')]);
const handoff = (over: Partial<Handoff>): Handoff => ({ legs: [], time: '08:25', kind: 'drop', by: 'j', children: ['n', 's'], at: [], where: '', event: null, state: 'set', doneAt: null, doneBy: null, ...over });

describe('careWords', () => {
  it('joins names the household’s way', () => {
    expect(joinNames([])).toBe('');
    expect(joinNames(['Nina'])).toBe('Nina');
    expect(joinNames(['Nina', 'Tim'])).toBe('Nina and Tim');
    expect(joinNames(['Nina', 'Tim', 'Pip'])).toBe('Nina, Tim and Pip');
  });

  it('shortens a helper’s name to its first word', () => {
    expect(shortName('Oma Rie')).toBe('Oma');
    expect(shortName('Rie')).toBe('Rie');
  });

  it('fills the kinds’ labels from the helpers’ names', () => {
    const names = kindNames(people, ['r', 'h']);
    expect(kindWords('helper-ours', names, 'short')).toBe('Oma at ours');
    expect(kindWords('helper-ours', names, 'label')).toBe('Oma and Opa at ours');
    expect(kindWords('helper-theirs', names, 'short')).toBe('At Oma’s');
    expect(kindWords('helper-theirs', names, 'label')).toBe('At Oma and Opa’s');
    expect(kindWords('school', names)).toBe('School');
  });

  it('says a handoff in a sentence', () => {
    expect(handoffWords(handoff({}), people)).toBe('Jelle drops off Nina and Tim');
    expect(handoffWords(handoff({ by: null, kind: 'pick', children: ['s'], state: 'open' }), people)).toBe('Nobody picks up Tim yet');
    expect(handoffWords(handoff({ by: 'r', kind: 'pick', state: 'done' }), people)).toBe('Oma Rie has Nina and Tim');
  });
});
