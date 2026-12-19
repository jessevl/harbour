/**
 * @file contactRecipients.test.ts
 * @description Who a mail from Contacts goes to: a person at their preferred address, a home as one home chip with its adults that have an address (not the kids), nobody when there is no address; and who writes in Harbour (an adult with an account) rather than through a mailto link.
 */
import { describe, expect, it } from 'vitest';
import type { Card } from '@/api/davTypes';
import { addressOf, homeRecipient, personRecipient, recipientsOf, writesInHarbour } from './contactRecipients';

const base = { book: 'b1', folder: '', href: 'x.vcf', etag: '"e"', version: '4.0', homes: [], updated: '' };
const fatima: Card = { ...base, id: 'p1', uid: 'urn:uuid:u1', kind: 'individual', name: { full: 'Fatima Benali' }, emails: [{ value: 'old@example.org' }, { value: 'fatima@example.org', pref: true }] };
const karim: Card = { ...base, id: 'p2', uid: 'urn:uuid:u2', kind: 'individual', name: { full: 'Karim Benali' } };
const yara: Card = { ...base, id: 'p3', uid: 'urn:uuid:u3', kind: 'individual', name: { full: 'Yara Benali' }, emails: [{ value: 'yara@example.org' }] };
const home: Card = {
  ...base,
  id: 'h1',
  uid: 'urn:uuid:uh',
  kind: 'group',
  name: { full: 'The Benali home' },
  members: [
    { card: 'urn:uuid:u1', id: 'p1', role: 'parent' },
    { card: 'urn:uuid:u2', id: 'p2', role: 'parent' },
    { card: 'urn:uuid:u3', id: 'p3', role: 'child' },
  ],
};
const byId = new Map([fatima, karim, yara, home].map((c) => [c.id, c]));

describe('recipients from cards', () => {
  it('writes to a person at their preferred address, or the one asked for', () => {
    expect(addressOf(fatima)).toBe('fatima@example.org');
    expect(personRecipient(fatima)).toEqual({ name: 'Fatima Benali', address: 'fatima@example.org', card: 'urn:uuid:u1', home: '', members: [] });
    expect(personRecipient(fatima, 'old@example.org')?.address).toBe('old@example.org');
    expect(personRecipient(karim)).toBeNull();
  });

  it('writes to a home as one chip with its adults that have an address', () => {
    expect(homeRecipient(home, byId)).toEqual({ name: 'The Benali home', address: '', card: '', home: 'urn:uuid:uh', members: [{ name: 'Fatima Benali', address: 'fatima@example.org', role: 'parent' }] });
    expect(homeRecipient({ ...home, members: [{ card: 'urn:uuid:u3', id: 'p3', role: 'child' }] }, byId)).toBeNull();
  });

  it('gives a card its Write', () => {
    expect(recipientsOf(home, byId).map((r) => r.name)).toEqual(['The Benali home']);
    expect(recipientsOf(fatima, byId).map((r) => r.address)).toEqual(['fatima@example.org']);
    expect(recipientsOf(karim, byId)).toEqual([]);
  });
});

describe('writesInHarbour', () => {
  it('is for an adult with a mail account; anyone else gets the mailto link', () => {
    expect(writesInHarbour('adult', { forbidden: false, accounts: 1 })).toBe(true);
    expect(writesInHarbour('adult', { forbidden: false, accounts: 0 })).toBe(false);
    expect(writesInHarbour('kid', { forbidden: true, accounts: 0 })).toBe(false);
    expect(writesInHarbour('contact', { forbidden: false, accounts: 1 })).toBe(false);
    expect(writesInHarbour(undefined, { forbidden: false, accounts: 1 })).toBe(false);
  });
});
