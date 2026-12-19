/**
 * @file zones.test.ts
 * @description Zone search by city, country and common name, and the offset words.
 */
import { describe, expect, it } from 'vitest';
import { offsetLabel, searchZones, zoneOption } from './zones';

const ids = (query: string) => searchZones(query).map((o) => o.id);

describe('searchZones', () => {
  it('finds a city by its name', () => {
    expect(ids('New York')[0]).toBe('America/New_York');
    expect(ids('tokyo')[0]).toBe('Asia/Tokyo');
    expect(ids('amster')[0]).toBe('Europe/Amsterdam');
  });
  it('finds a country or a common name', () => {
    expect(ids('India')[0]).toMatch(/^Asia\/(Kolkata|Calcutta)$/);
    expect(ids('holland')[0]).toBe('Europe/Amsterdam');
    expect(ids('Pacific')[0]).toBe('America/Los_Angeles');
    expect(ids('Japan')[0]).toBe('Asia/Tokyo');
  });
  it('still takes the zone id and finds nothing for nonsense', () => {
    expect(ids('America/New_York')[0]).toBe('America/New_York');
    expect(ids('qqqxz')).toEqual([]);
    expect(ids('')).toEqual([]);
  });
});

describe('offsetLabel', () => {
  it('reads the offset in words, with half hours', () => {
    const winter = new Date('2026-12-01T12:00:00Z');
    expect(offsetLabel('America/New_York', winter)).toBe('UTC−5');
    expect(offsetLabel('Asia/Kolkata', winter)).toBe('UTC+5:30');
    expect(offsetLabel('Europe/Amsterdam', winter)).toBe('UTC+1');
    expect(zoneOption('Asia/Tokyo', winter).label).toBe('Tokyo · UTC+9');
  });
});
