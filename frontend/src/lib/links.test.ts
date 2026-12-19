/**
 * @file links.test.ts
 * @description Web addresses in text and the map link for a place: only http and https, trailing punctuation left out, an address as a place opens itself, anything else the OpenStreetMap search.
 */
import { describe, expect, it } from 'vitest';
import { linksIn, mapLink, splitLinks } from './links';

describe('splitLinks', () => {
  it('cuts text at web addresses and leaves the punctuation after them', () => {
    expect(splitLinks('See https://example.com/a?b=1, then go.')).toEqual(['See ', 'https://example.com/a?b=1', ', then go.']);
    expect(splitLinks('No links here')).toEqual(['No links here']);
  });
  it('makes only http and https addresses links', () => {
    expect(linksIn('javascript:alert(1) mailto:a@b.nl ftp://x.org http://ok.nl')).toEqual(['http://ok.nl']);
  });
  it('lists each address once', () => {
    expect(linksIn('https://a.nl and https://a.nl and https://b.nl')).toEqual(['https://a.nl', 'https://b.nl']);
  });
});

describe('mapLink', () => {
  it('opens the phone or tablet own maps app', () => {
    expect(mapLink('Sportpark Zuid, Amsterdam', 'android')).toBe('geo:0,0?q=Sportpark%20Zuid%2C%20Amsterdam');
    expect(mapLink('Sportpark Zuid, Amsterdam', 'ios')).toBe('https://maps.apple.com/?q=Sportpark%20Zuid%2C%20Amsterdam');
  });
  it('searches OpenStreetMap on a desktop, encoded', () => {
    expect(mapLink('Sportpark Zuid, Amsterdam', 'desktop')).toBe('https://www.openstreetmap.org/search?query=Sportpark%20Zuid%2C%20Amsterdam');
  });
  it('opens a place that is an address as it is', () => {
    expect(mapLink(' https://meet.example.com/room ', 'android')).toBe('https://meet.example.com/room');
  });
  it('has no link for an empty place', () => {
    expect(mapLink('  ')).toBeNull();
  });
});
