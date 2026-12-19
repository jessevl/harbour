/**
 * @file travel.test.ts
 * @description The travel choices, their words, when to leave and the lead-in's span.
 */
import { describe, expect, it } from 'vitest';
import { leadIn, leadOver, leaveWords, travelLabel, TRAVEL_CHOICES } from './travel';

describe('travel', () => {
  it('offers none, 15, 30, 45, 1 h and 1 h 30 in words', () => {
    expect(TRAVEL_CHOICES.map(travelLabel)).toEqual(['None', '15 min', '30 min', '45 min', '1 h', '1 h 30']);
  });
  it('says when to leave', () => {
    expect(leaveWords('08:55', 45)).toBe('Leave 08:10');
    expect(leaveWords('00:20', 30)).toBe('Leave 23:50 the day before');
    expect(leaveWords('09:00', 0)).toBeNull();
    expect(leaveWords('', 30)).toBeNull();
  });
  it('spans the lead-in on the start day only', () => {
    expect(leadIn(540, 60)).toEqual([480, 540]);
    expect(leadIn(20, 30)).toEqual([0, 20]);
    expect(leadIn(0, 30)).toBeNull();
    expect(leadIn(540, 0)).toBeNull();
  });
  it('spans the lead-in that falls on the evening before', () => {
    expect(leadOver(20, 30)).toEqual([1430, 1440]);
    expect(leadOver(0, 30)).toEqual([1410, 1440]);
    expect(leadOver(30, 30)).toBeNull();
    expect(leadOver(540, 30)).toBeNull();
    expect(leadOver(20, 0)).toBeNull();
  });
});
