/**
 * @file eventOrigin.test.ts
 * @description The origin line for each source: a calendar's own line from the server, a mail with and without its thread, and the care plan of one child, of two, and of children this device does not know.
 */
import { describe, expect, it } from 'vitest';
import type { Person } from '@/api/types';
import { carePlanLine, originOf } from './eventOrigin';

const person = (id: string, name: string): Person => ({ id, name, initial: name.slice(0, 1), hue: 'blue', role: 'kid', admin: false, email: '', hasSignIn: false, birthDate: '', schoolGroup: '' });
const people = [person('nina', 'Nina'), person('tim', 'Tim'), person('thomas', 'Thomas')];
const plain = { source: null, plan: null };

describe('originOf', () => {
  it('takes the calendar’s line', () => {
    expect(originOf(plain, { origin: 'Outlook (work) · read-only', name: 'Work' }, people)).toEqual({ line: 'Outlook (work) · read-only', thread: null });
    expect(originOf(plain, { origin: 'Your calendar', name: 'Personal' }, people).line).toBe('Your calendar');
  });

  it('falls back to the calendar’s name when the server gave no line', () => {
    expect(originOf(plain, { name: 'Work' }, people).line).toBe('Work');
    expect(originOf(plain, undefined, people).line).toBe('A calendar');
  });

  it('names the mail, with its thread only for a reader', () => {
    const read = { plan: null, source: { messageId: '<m>', thread: 'thr1', label: 'From a mail from De Berkhof' } };
    expect(originOf(read, { origin: 'Family calendar', name: 'Family' }, people)).toEqual({ line: 'From a mail from De Berkhof', thread: 'thr1' });
    expect(originOf({ ...read, source: { ...read.source, thread: '' } }, undefined, people)).toEqual({ line: 'From a mail from De Berkhof', thread: null });
  });

  it('names the care plan by its children', () => {
    expect(originOf({ source: null, plan: { children: ['nina'] } }, { origin: 'Family calendar', name: 'Family' }, people).line).toBe('From Nina’s care plan');
    expect(carePlanLine(['nina', 'tim'], people)).toBe('From Nina and Tim’s care plan');
    expect(carePlanLine(['thomas'], people)).toBe('From Thomas’ care plan');
    expect(carePlanLine(['someone-else'], people)).toBe('From the care plan');
  });
});
