/**
 * @file mailSearchQuery.test.ts
 * @description Typed `from:`, `to:`, `has:attachment`, `after:`, `before:`, `in:`, `is:unread` and `is:starred` become filters and leave the words (quotes, case, a bare or empty filter word, a day that is not one), typed filters win over set ones, the URL and the API query carry only set filters, the URL is read back, an empty search is told from one that has a filter, a search is kept as the text that makes it and read back from it, and a search is said in words.
 */
import { describe, expect, it } from 'vitest';
import { apiQuery, describeSearch, filtersFromSearch, isEmptySearch, mergeFilters, NO_FILTERS, parseSearchInput, queryText, readDay, savedSearchParams, searchParams, filterCount } from './mailSearchQuery';

const typed = (over: Partial<typeof NO_FILTERS> = {}) => {
  const all = { ...NO_FILTERS, ...over };
  return { from: all.from, to: all.to, has: all.has, after: all.after, before: all.before, in: all.in, unread: all.unread, starred: all.starred };
};

describe('parseSearchInput', () => {
  it('leaves plain words alone', () => {
    expect(parseSearchInput('sports day')).toEqual({ q: 'sports day', ...typed() });
  });

  it('takes from: and has:attachment out of the words', () => {
    expect(parseSearchInput('trip from:zoe@school.example has:attachment form')).toEqual({ q: 'trip form', ...typed({ from: 'zoe@school.example', has: true }) });
    expect(parseSearchInput('HAS:Attachment From:Zoe')).toEqual({ q: '', ...typed({ from: 'Zoe', has: true }) });
  });

  it('reads a quoted sender', () => {
    expect(parseSearchInput('from:"Juf Marieke" rooster')).toEqual({ q: 'rooster', ...typed({ from: 'Juf Marieke' }) });
  });

  it('keeps a bare from: and other has: values as words', () => {
    expect(parseSearchInput('from: has:photo')).toEqual({ q: 'from: has:photo', ...typed() });
  });

  it('reads to:, the days, in: and is:', () => {
    expect(parseSearchInput('trip to:mila after:2026/11/1 before:2026-11-13 in:"Kids school" is:unread IS:Starred')).toEqual({
      q: 'trip',
      ...typed({ to: 'mila', after: '2026-11-01', before: '2026-11-13', in: 'Kids school', unread: true, starred: true }),
    });
  });

  it('keeps a day that is not one, and other is: values, as words', () => {
    expect(parseSearchInput('after:soon before:2026-02-30 is:important')).toEqual({ q: 'after:soon before:2026-02-30 is:important', ...typed() });
  });
});

describe('readDay', () => {
  it('reads a day with dashes or slashes and refuses one that is not on the calendar', () => {
    expect(readDay('2026-1-5')).toBe('2026-01-05');
    expect(readDay('2026/12/31')).toBe('2026-12-31');
    expect(readDay('2026-13-01')).toBe('');
    expect(readDay('yesterday')).toBe('');
  });
});

describe('filters', () => {
  it('lets typed filters win and keeps the account', () => {
    expect(mergeFilters({ ...NO_FILTERS, from: 'a@x', has: true, account: 'acc1' }, typed({ from: 'b@x' }))).toEqual({ ...NO_FILTERS, from: 'b@x', has: true, account: 'acc1' });
    expect(mergeFilters({ ...NO_FILTERS, in: 'inbox', unread: true }, typed({ in: 'spam', starred: true }))).toEqual({ ...NO_FILTERS, in: 'spam', unread: true, starred: true });
    expect(mergeFilters(NO_FILTERS, typed())).toEqual(NO_FILTERS);
  });

  it('puts only set filters in the URL and the API query', () => {
    expect(searchParams('trip', NO_FILTERS)).toEqual({ q: 'trip' });
    expect(searchParams('', { ...NO_FILTERS, from: 'zoe@x', has: true, account: 'acc1' })).toEqual({ q: '', from: 'zoe@x', has: 'attachment', account: 'acc1' });
    expect(searchParams('', { ...NO_FILTERS, to: 'mila', after: '2026-11-01', before: '2026-11-13', in: 'spam', unread: true, starred: true })).toEqual({ q: '', to: 'mila', after: '2026-11-01', before: '2026-11-13', in: 'spam', is: 'unread,starred' });
    expect(apiQuery('trip', { ...NO_FILTERS, starred: true })).toEqual({ q: 'trip', is: 'starred', limit: 30 });
  });

  it('reads the URL, dropping what is not a filter', () => {
    expect(filtersFromSearch({ from: ' zoe@x ', has: 'attachment', account: 'acc1' })).toEqual({ ...NO_FILTERS, from: 'zoe@x', has: true, account: 'acc1' });
    expect(filtersFromSearch({ from: 12345, has: 'photo', account: 7 })).toEqual({ ...NO_FILTERS, from: '12345' });
    expect(filtersFromSearch({ to: 'mila', after: '2026-11-01', before: 'nope', in: 'Receipts', is: 'starred,unread' })).toEqual({ ...NO_FILTERS, to: 'mila', after: '2026-11-01', in: 'Receipts', unread: true, starred: true });
  });

  it('tells an empty search from a filtered one', () => {
    expect(isEmptySearch(' ', NO_FILTERS)).toBe(true);
    expect(isEmptySearch('', { ...NO_FILTERS, has: true })).toBe(false);
    expect(isEmptySearch('', { ...NO_FILTERS, in: 'spam' })).toBe(false);
    expect(isEmptySearch('', { ...NO_FILTERS, after: '2026-11-01' })).toBe(false);
    expect(isEmptySearch('', { ...NO_FILTERS, account: 'acc1' })).toBe(true);
  });
});

describe('saved searches', () => {
  it('keeps a search as the text that makes it, and reads it back', () => {
    const f = { ...NO_FILTERS, from: 'Juf Marieke', in: 'Kids school', after: '2026-11-01', unread: true, account: 'acc1' };
    const text = queryText(' trip ', f);
    expect(text).toBe('trip from:"Juf Marieke" after:2026-11-01 in:"Kids school" is:unread');
    expect(savedSearchParams(text, 'acc1')).toEqual(searchParams('trip', f));
    expect(queryText('', { ...NO_FILTERS, starred: true })).toBe('is:starred');
  });
});

describe('describeSearch', () => {
  it('says the words and filters', () => {
    expect(describeSearch('trip', { ...NO_FILTERS, from: 'zoe@x', unread: true, after: '2026-11-01' }, (d) => `day ${d}`)).toBe('“trip”, mail from zoe@x, unread, from day 2026-11-01');
    expect(describeSearch('', { ...NO_FILTERS, in: 'spam', starred: true })).toBe('in spam, starred');
  });
});

describe('filterCount', () => {
  it('counts every filter that is on, and nothing for plain words', () => {
    expect(filterCount(NO_FILTERS)).toBe(0);
    expect(filterCount({ ...NO_FILTERS, from: 'koos@x.test', has: true, after: '2026-11-01', unread: true })).toBe(4);
  });
});
