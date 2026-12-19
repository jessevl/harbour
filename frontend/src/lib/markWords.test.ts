/**
 * @file markWords.test.ts
 * @description Which parts of a hit are marked: case and accents are ignored, a phrase is one word, one-letter words are left alone.
 */
import { describe, expect, it } from 'vitest';
import { aroundFirstMatch, markRuns, searchWords } from './markWords';

describe('markWords', () => {
  it('takes words and quoted phrases, not single letters', () => {
    expect(searchWords('Koos "play date" a')).toEqual(['koos', 'play date']);
  });
  it('marks matches ignoring case and accents', () => {
    expect(markRuns('Café with KOOS', ['cafe', 'koos'])).toEqual([
      { text: 'Café', marked: true },
      { text: ' with ', marked: false },
      { text: 'KOOS', marked: true },
    ]);
  });
  it('marks at the start of a word only, never inside one', () => {
    expect(markRuns('Friday Sports day', ['day'])).toEqual([
      { text: 'Friday Sports ', marked: false },
      { text: 'day', marked: true },
    ]);
    expect(markRuns('Days off', ['day'])).toEqual([
      { text: 'Day', marked: true },
      { text: 's off', marked: false },
    ]);
  });
  it('knows word starts in other scripts (é, ü) and after punctuation', () => {
    expect(markRuns('Über-Café ünder', ['ub', 'un']).map((r) => r.marked)).toEqual([true, false, true, false]);
    expect(markRuns('Fête (été)', ['ete'])).toEqual([
      { text: 'Fête (', marked: false },
      { text: 'été', marked: true },
      { text: ')', marked: false },
    ]);
  });
  it('returns the text as one run when nothing matches', () => {
    expect(markRuns('Hello', ['zz'])).toEqual([{ text: 'Hello', marked: false }]);
  });
});

describe('aroundFirstMatch', () => {
  it('starts a few words before a match that is far in, with an ellipsis', () => {
    const text = 'Dear parents, On Friday 13 November group 5 has its sports day at Sports park West.';
    expect(aroundFirstMatch(text, ['sports', 'day'])).toBe('… 13 November group 5 has its sports day at Sports park West.');
  });
  it('leaves a text whose match is near its start, or has none, as it is', () => {
    expect(aroundFirstMatch('Sports day on Friday', ['sports'])).toBe('Sports day on Friday');
    expect(aroundFirstMatch('Nothing here at all, nothing to show, really nothing', ['zz'])).toBe('Nothing here at all, nothing to show, really nothing');
  });
});
