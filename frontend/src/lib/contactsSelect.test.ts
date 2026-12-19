/**
 * @file contactsSelect.test.ts
 * @description The folder counts (people and homes per folder, "Not filed"), the views, the All / Homes / People filter, search, sort, the home line and the Coming up sentence.
 */
import { describe, expect, it } from 'vitest';
import type { Birthday, Card } from '@/api/davTypes';
import { birthdayWhen, byKind, comingUpText, countOf, folderCounts, homeLine, inView, listedOf, searchCards, sharedWords, sortCards } from './contactsSelect';

const card = (id: string, name: string, over: Partial<Card> = {}): Card => ({ id, book: 'fam', folder: 'school', href: `${id}.vcf`, uid: id, etag: '"e"', version: '4.0', homes: [], updated: '2026-11-01', kind: 'individual', name: { full: name, given: name.split(' ')[0] ?? name }, ...over });

const CARDS: Card[] = [
  card('a', 'Wil de Vries', { phones: [{ value: '06 1234 5601' }], emails: [{ value: 'wil@example.org' }] }),
  card('b', 'Koos Bakker'),
  card('h1', 'The de Vries home', { kind: 'group', members: [{ card: 'u1', id: 'a', role: 'parent' }, { card: 'u2', id: 'linde', role: 'child' }], knowsVia: [{ person: 'nina', how: 'same class as Linde' }] }),
  card('c', 'VV Parkland', { folder: 'clubs', kind: 'org' }),
  card('d', 'Loose card', { folder: '' }),
  card('e', 'In the other book', { book: 'mine', folder: 'work' }),
];

describe('folder counts', () => {
  it('counts people and homes per folder of one book, and the cards without a folder', () => {
    const { folders, unfiled } = folderCounts(CARDS, 'fam');
    expect(folders.get('school')).toEqual({ people: 2, homes: 1 });
    expect(folders.get('clubs')).toEqual({ people: 1, homes: 0 });
    expect(unfiled).toBe(1);
    expect(folders.has('work')).toBe(false);
  });

  it('follows a card moved to another folder', () => {
    const moved = CARDS.map((c) => (c.id === 'b' ? { ...c, folder: 'clubs' } : c));
    const { folders } = folderCounts(moved, 'fam');
    expect(folders.get('school')).toEqual({ people: 1, homes: 1 });
    expect(folders.get('clubs')).toEqual({ people: 2, homes: 0 });
  });

  it('counts a list', () => {
    expect(countOf(CARDS)).toEqual({ people: 5, homes: 1 });
  });
});

describe('the rows of a list', () => {
  it('shows a member under their home, so the counts are of the rows', () => {
    const school = inView(CARDS.map((c) => (c.id === 'a' ? { ...c, homes: ['h1'] } : c)), { book: 'fam', folder: 'school' });
    expect(listedOf(school).map((c) => c.id)).toEqual(['b', 'h1']);
    expect(countOf(listedOf(school))).toEqual({ people: 1, homes: 1 });
  });

  it('keeps a member whose home is in another folder as a row of their own', () => {
    const elsewhere = [card('m', 'Mila Visser', { homes: ['h9'] }), card('n', 'Nina', {})];
    expect(listedOf(elsewhere).map((c) => c.id)).toEqual(['m', 'n']);
  });

  it('says who sees a book', () => {
    expect(sharedWords({ family: true })).toBe('Shared with the household');
    expect(sharedWords({ family: false })).toBe('Only you');
  });
});

describe('views, filters, search and sort', () => {
  it('shows a folder, the cards without one, or a whole book', () => {
    expect(inView(CARDS, { book: 'fam', folder: 'school' }).map((c) => c.id)).toEqual(['a', 'b', 'h1']);
    expect(inView(CARDS, { book: 'fam', folder: '' }).map((c) => c.id)).toEqual(['d']);
    expect(inView(CARDS, { book: 'mine' }).map((c) => c.id)).toEqual(['e']);
  });

  it('filters homes and people', () => {
    expect(byKind(CARDS, 'homes').map((c) => c.id)).toEqual(['h1']);
    expect(byKind(CARDS, 'people')).toHaveLength(5);
    expect(byKind(CARDS, 'all')).toHaveLength(6);
  });

  it('searches names, e-mail addresses and numbers, every word having to match', () => {
    expect(searchCards(CARDS, 'wil').map((c) => c.id)).toEqual(['a']);
    expect(searchCards(CARDS, 'vries home').map((c) => c.id)).toEqual(['h1']);
    expect(searchCards(CARDS, 'example.org').map((c) => c.id)).toEqual(['a']);
    expect(searchCards(CARDS, '06 1234').map((c) => c.id)).toEqual(['a']);
    expect(searchCards(CARDS, '')).toHaveLength(6);
  });

  it('sorts by name either way, or by the last change', () => {
    const names = (order: Parameters<typeof sortCards>[1]) => sortCards(CARDS.slice(0, 2), order).map((c) => c.name.full);
    expect(names('name')).toEqual(['Koos Bakker', 'Wil de Vries']);
    expect(names('name-desc')).toEqual(['Wil de Vries', 'Koos Bakker']);
    const recent = sortCards([card('x', 'Old', { updated: '2026-01-01' }), card('y', 'New', { updated: '2026-11-01' })], 'recent');
    expect(recent.map((c) => c.id)).toEqual(['y', 'x']);
  });
});

describe('lines and Coming up', () => {
  it('writes the line under a home from its child and who knows it', () => {
    const byId = new Map([['linde', card('linde', 'Linde de Vries')]]);
    expect(homeLine(CARDS[2] as Card, byId, () => 'Nina')).toBe('Linde’s family · Nina’s friend');
  });

  it('names a day within the coming week by its weekday and a later one by its date', () => {
    expect(birthdayWhen('2026-11-08', '2026-11-02')).toBe('on Sunday');
    expect(birthdayWhen('2026-12-02', '2026-11-02')).toBe('on 2 December');
    expect(birthdayWhen('2026-11-02', '2026-11-02')).toBe('today');
  });

  it('writes the sentences soonest first', () => {
    const b = (shortName: string, date: string, turns: number | null): Birthday => ({ card: shortName, book: 'fam', name: shortName, shortName, date, turns, user: '' });
    expect(comingUpText([b('Linde', '2026-12-02', 9), b('Opa', '2026-11-08', 74)], '2026-11-02')).toBe('Opa turns 74 on Sunday. Linde turns 9 on 2 December.');
    expect(comingUpText([b('Rie', '2026-11-20', null)], '2026-11-02')).toBe('Rie has a birthday on 20 November.');
  });
});

describe('addresses and birthdays', () => {
  it('writes an address on one line and finds the next birthday and the age it makes', async () => {
    const { addressLine, nextBirthday } = await import('./contactsSelect');
    expect(addressLine(card('x', 'X', { addresses: [{ street: 'Kerkstraat 3', postcode: '4811 AB', locality: 'Breda' }] }))).toBe('Kerkstraat 3, 4811 AB Breda');
    expect(addressLine(card('x', 'X'))).toBe('');
    expect(nextBirthday('2017-12-02', '2026-11-02')).toEqual({ date: '2026-12-02', turns: 9 });
    expect(nextBirthday('2017-03-02', '2026-11-02')).toEqual({ date: '2027-03-02', turns: 10 });
    expect(nextBirthday('--12-02', '2026-11-02')).toEqual({ date: '2026-12-02', turns: null });
    expect(nextBirthday(undefined, '2026-11-02')).toBeNull();
  });
});
