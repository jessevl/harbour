/**
 * @file calendarImport.test.ts
 * @description Which calendars a file may go into (your own first, Family for adults, never a feed or a computed calendar) and the toast's words after an import.
 */
import { describe, expect, it } from 'vitest';
import type { CalCollection } from '@/api/davTypes';
import { importChoices, importedWords } from './calendarImport';

const cal = (over: Partial<CalCollection>): CalCollection => ({
  id: 'x', kind: 'calendar', slug: 'personal', name: 'Jelle', hue: 'blue', description: '', owner: 'me', family: false, source: 'local', computed: '', component: 'VEVENT', work: false, leaveOut: false, readOnly: false, level: 'everything', order: 0, davPath: '', modseq: 0, ruleEpoch: 0, ...over,
});

const all = [
  cal({ id: 'fam', slug: 'family', name: 'Family', owner: '', family: true }),
  cal({ id: 'side', slug: 'side', name: 'Band', order: 2 }),
  cal({ id: 'mine', order: 1 }),
  cal({ id: 'feed', slug: 'club', source: 'ics', readOnly: true }),
  cal({ id: 'meals', slug: 'meals', owner: '', source: 'computed', computed: 'meals', readOnly: true }),
  cal({ id: 'mila', owner: 'mila', readOnly: true }),
];

describe('importChoices', () => {
  it('offers your own calendars, Your calendar first, and Family to an adult', () => {
    expect(importChoices(all, 'me', true)).toEqual([
      { id: 'mine', name: 'Your calendar' },
      { id: 'side', name: 'Band' },
      { id: 'fam', name: 'Family calendar' },
    ]);
  });

  it('offers a kid only their own', () => {
    expect(importChoices(all, 'me', false).map((c) => c.id)).toEqual(['mine', 'side']);
  });
});

describe('importedWords', () => {
  it('says what was added and updated', () => {
    expect(importedWords({ added: 1, updated: 0 })).toBe('Added 1 event');
    expect(importedWords({ added: 12, updated: 0 })).toBe('Added 12 events');
    expect(importedWords({ added: 2, updated: 1 })).toBe('Added 2 events, updated 1');
    expect(importedWords({ added: 0, updated: 3 })).toBe('Updated 3 events');
  });
});
