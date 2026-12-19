/**
 * @file careWeek.test.ts
 * @description The care week's layout and words from a fixture of the seed's case: the 08:00 to 18:00 axis and the 12:30 line, block positions, Full day and Half day, the status line, and what the helpers' cells say.
 * Used by: the test run.
 */
import { describe, expect, it } from 'vitest';
import type { CareBlock, CareStatus, Handoff, HelpersDay } from '@/api/careTypes';
import type { Person } from '@/api/types';
import { peopleById } from '@/ui/care/careWords';
import { DEFAULT_AXIS, axisOf, childSub, middayY, blockBox, blocksOf, handoffWhere, helpersCell, spanWord, statusParts, weekdayNumber, yOf } from './careWeek';

const H = 150;
const person = (id: string, name: string): Person => ({ id, name, initial: name[0] ?? '', hue: 'gray', role: 'kid', admin: false, email: '', hasSignIn: false, birthDate: '', schoolGroup: '' });
const people = peopleById([person('n', 'Nina'), person('s', 'Tim'), person('p', 'Pip'), person('r', 'Oma Rie')]);

describe('the care axis', () => {
  it('reads the settings’ day', () => {
    expect(axisOf({ start: '08:00', midday: '12:30', end: '18:00' })).toEqual({ start: 480, midday: 750, end: 1080 });
  });

  it('puts times on 150 px for 08:00 to 18:00', () => {
    expect(yOf('08:00', DEFAULT_AXIS, H)).toBe(0);
    expect(yOf('18:00', DEFAULT_AXIS, H)).toBe(H);
    expect(yOf('12:30', DEFAULT_AXIS, H)).toBe(67.5);
    expect(yOf('07:00', DEFAULT_AXIS, H)).toBe(0);
    expect(yOf('19:30', DEFAULT_AXIS, H)).toBe(H);
  });

  it('puts the line between the halves at 12:30', () => {
    expect(middayY(DEFAULT_AXIS, H)).toBe(67.5);
  });

  it('sizes a block from its times', () => {
    expect(blockBox({ from: '08:30', to: '15:00' }, DEFAULT_AXIS, H)).toEqual({ top: 7.5, height: 97.5 });
    expect(blockBox({ from: '15:00', to: '18:00' }, DEFAULT_AXIS, H)).toEqual({ top: 105, height: 45 });
  });

  it('calls a block that crosses 12:30 a full day', () => {
    expect(spanWord({ from: '08:30', to: '15:00' }, DEFAULT_AXIS)).toBe('Full day');
    expect(spanWord({ from: '08:00', to: '18:00' }, DEFAULT_AXIS)).toBe('Full day');
    expect(spanWord({ from: '08:30', to: '12:30' }, DEFAULT_AXIS)).toBe('Half day');
    expect(spanWord({ from: '12:30', to: '18:00' }, DEFAULT_AXIS)).toBe('Half day');
    expect(spanWord({ from: '15:00', to: '18:00' }, DEFAULT_AXIS)).toBe('Half day');
  });

  it('orders a child’s blocks by start', () => {
    const b = (child: string, from: string) => ({ key: `${child}${from}`, child, from, to: '18:00' }) as CareBlock;
    expect(blocksOf([b('n', '15:00'), b('s', '08:00'), b('n', '08:30')], 'n').map((x) => x.from)).toEqual(['08:30', '15:00']);
  });
});

describe('the status line', () => {
  const status = (over: Partial<CareStatus>): CareStatus => ({ children: 3, careDays: 14, openHandoffs: [], ...over });

  it('is the seed’s line for the seed week', () => {
    expect(statusParts(status({ openHandoffs: [{ date: '2026-11-11', time: '16:45' }] }))).toEqual(['3 children · 14 care days', 'Every handoff has someone, except Wed 16:45']);
  });

  it('drops the exception once cleared', () => {
    expect(statusParts(status({}))).toEqual(['3 children · 14 care days', 'Every handoff has someone']);
  });

  it('names a few open handoffs and counts many', () => {
    const open = (n: number) => Array.from({ length: n }, (_, i) => ({ date: `2026-11-${String(9 + i).padStart(2, '0')}`, time: '08:25' }));
    expect(statusParts(status({ openHandoffs: open(2) }))[1]).toBe('Every handoff has someone, except Mon 08:25 and Tue 08:25');
    expect(statusParts(status({ openHandoffs: open(4) }))[1]).toBe('4 handoffs have no one yet');
  });
});

describe('the helpers row', () => {
  const day = (over: Partial<HelpersDay>): HelpersDay => ({ helpers: ['r'], state: 'busy', entries: [], ...over });

  it('says free and away', () => {
    expect(helpersCell(day({ state: 'free' }), people)).toEqual(['Free']);
    expect(helpersCell(day({ state: 'away' }), people)).toEqual(['Away']);
  });

  it('says what they do and from when', () => {
    expect(helpersCell(day({ entries: [{ kind: 'helper-ours', from: '12:00', children: ['p', 'n', 's'] }] }), people)).toEqual(['At ours from 12:00']);
    expect(helpersCell(day({ entries: [{ kind: 'helper-theirs', from: '12:30', children: ['n', 's'] }] }), people)).toEqual(['Nina, Tim from 12:30']);
    expect(helpersCell(day({ entries: [{ kind: 'helper-theirs', from: '12:00', children: ['p'] }] }), people)).toEqual(['Pip from 12:00']);
  });
});

describe('where a handoff happens', () => {
  const handoff = { at: ['pl1', 'helper-theirs'], where: '' } as Handoff;
  it('uses place names and the kind’s words', () => {
    expect(handoffWhere(handoff, new Map([['pl1', 'De Rozenhoek']]), people, ['r'])).toBe('De Rozenhoek, At Oma’s');
    expect(handoffWhere({ ...handoff, where: 'Sports park West' }, new Map(), people, [])).toBe('Sports park West');
  });
});

describe('weekday numbers', () => {
  it('count from Monday', () => {
    expect(weekdayNumber('2026-11-09')).toBe(1);
    expect(weekdayNumber('2026-11-13')).toBe(5);
    expect(weekdayNumber('2026-11-15')).toBe(7);
  });
});

describe('what sits under a child’s name', () => {
  it('is the school group, else the age', () => {
    expect(childSub('group 5', '2017-03-02', '2026-11-09')).toBe('Group 5');
    expect(childSub(undefined, '2024-01-20', '2026-11-09')).toBe('2 years');
    expect(childSub('', '2025-05-20', '2026-11-09')).toBe('1 year');
    expect(childSub('', '2026-05-20', '2026-11-09')).toBe('5 months');
    expect(childSub('', '', '2026-11-09')).toBe('');
  });
});
