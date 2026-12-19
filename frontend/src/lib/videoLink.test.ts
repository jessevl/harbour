/**
 * @file videoLink.test.ts
 * @description Runs every case of shared/video-vectors.json (the same file the Go twin runs) through videoLink, and the words of the Join label.
 * Used by: Vitest.
 */
import { describe, expect, it } from 'vitest';
import vectors from '@shared/video-vectors.json';
import { joinLabel, newJitsiLink, pastedCall, videoLink, type VideoLink, type VideoSources } from './videoLink';

interface Case {
  name: string;
  in: VideoSources;
  out: VideoLink | null;
}

const cases = vectors.cases as unknown as Case[];

describe('shared/video-vectors.json', () => {
  it('has its cases', () => {
    expect(cases.length).toBeGreaterThanOrEqual(10);
  });

  it.each(cases.map((c) => [c.name, c] as const))('%s', (_name, c) => {
    expect(videoLink(c.in)).toEqual(c.out);
  });
});

describe('joinLabel', () => {
  it('names the service', () => {
    expect(joinLabel({ url: 'https://zoom.us/j/1', service: 'Zoom' })).toBe('Join the Zoom call');
  });
});

describe('adding a call', () => {
  it('makes an unguessable Jitsi room that Join recognises', () => {
    const a = newJitsiLink();
    const b = newJitsiLink();
    expect(a).toMatch(/^https:\/\/meet\.jit\.si\/harbour-[0-9a-f]{32}$/);
    expect(a).not.toBe(b);
    expect(videoLink({ conference: a })?.service).toBe('Jitsi');
  });
  it('accepts a pasted link on a known service only', () => {
    expect(pastedCall(' https://us02web.zoom.us/j/123 ')?.service).toBe('Zoom');
    expect(pastedCall('https://example.com/room')).toBeNull();
    expect(pastedCall('hello')).toBeNull();
  });
});

describe('isMeetingPlace', () => {
  it('knows a place that only names a meeting service', async () => {
    const { isMeetingPlace } = await import('./videoLink');
    expect(['Teams', ' zoom ', 'Google Meet', 'Microsoft Teams meeting'].every(isMeetingPlace)).toBe(true);
    expect(['Teamsterstraat 4', 'Meeting room Teams', 'School'].some(isMeetingPlace)).toBe(false);
  });
});
