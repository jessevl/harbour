/**
 * @file contactsEdit.test.ts
 * @description The Edit card form: an untouched form changes nothing, each edited field becomes one `{from, to}` change that keeps the stored row's other parts, blank rows are dropped, the changes lie over the card for the device, and the save checks.
 */
import { describe, expect, it } from 'vitest';
import type { Card } from '@/api/davTypes';
import { applyChanges, changesFromForm, composeName, editProblem, emptyAddress, formFromCard } from './contactsEdit';

const card: Card = {
  id: 'c1', book: 'b1', folder: '', href: 'c1.vcf', uid: 'u1', etag: '"e"', version: '3.0', homes: [], updated: '', kind: 'individual',
  name: { full: 'Fatima Benali', given: 'Fatima', family: 'Benali' },
  org: 'Rozenhoek School',
  phones: [{ value: '+31 6 12345678', types: ['cell', 'voice'], pref: true }, { value: '010 123 4567' }],
  emails: [{ value: 'f@example.org', types: ['work'] }],
  addresses: [{ street: 'Lindelaan 12', locality: 'Parkland', postcode: '4871 AB', country: 'Netherlands', types: ['home'] }],
  birthday: '--12-02',
  notes: 'Class 4B',
  urls: ['https://example.org'],
};

describe('contacts edit', () => {
  it('changes nothing for an untouched form', () => {
    expect(changesFromForm(card, formFromCard(card))).toEqual({});
  });

  it('makes one change per edited field and keeps what the form does not show', () => {
    const form = formFromCard(card);
    form.phones.push({ key: 'n', base: {}, value: ' +31 6 55501234 ', types: ['cell'] });
    form.phones = form.phones.map((p, i) => (i === 1 ? { ...p, value: '010 765 4321' } : p));
    form.nickname = 'Fat';
    form.addresses = form.addresses.map((a) => ({ ...a, street: 'Kerkstraat 1' }));
    form.birthday = '2018-12-02';
    form.urls = [];
    const changes = changesFromForm(card, form);
    expect(Object.keys(changes).sort()).toEqual(['addresses', 'birthday', 'nickname', 'phones', 'urls']);
    expect(changes.phones?.to).toEqual([
      { value: '+31 6 12345678', types: ['cell', 'voice'], pref: true },
      { value: '010 765 4321' },
      { value: '+31 6 55501234', types: ['cell'] },
    ]);
    expect(changes.phones?.from).toEqual(card.phones);
    expect(changes.addresses?.to).toEqual([{ street: 'Kerkstraat 1', locality: 'Parkland', postcode: '4871 AB', country: 'Netherlands', types: ['home'] }]);
    expect(changes.nickname).toEqual({ from: '', to: 'Fat' });
    expect(changes.urls).toEqual({ from: ['https://example.org'], to: [] });
  });

  it('drops blank rows, so clearing a number removes it', () => {
    const form = formFromCard(card);
    form.phones = form.phones.map((p) => ({ ...p, value: '' }));
    form.addresses.push(emptyAddress());
    expect(changesFromForm(card, form).phones?.to).toEqual([]);
    expect(changesFromForm(card, form).addresses).toBeUndefined();
  });

  it('writes a changed name with its parts, and the display name from them', () => {
    const form = formFromCard(card);
    form.family = 'Benali-Jansen';
    form.full = composeName(form);
    expect(changesFromForm(card, form).name?.to).toEqual({ full: 'Fatima Benali-Jansen', given: 'Fatima', family: 'Benali-Jansen' });
  });

  it('lays the changes over the card, and an emptied field leaves it', () => {
    const form = formFromCard(card);
    form.notes = '';
    form.org = 'Zon';
    const next = applyChanges(card, changesFromForm(card, form));
    expect(next.org).toBe('Zon');
    expect(next.notes).toBeUndefined();
    expect(next.phones).toEqual(card.phones);
  });

  it('stops a save without a name or with a birthday no one can read', () => {
    const form = formFromCard(card);
    expect(editProblem(form)).toBeNull();
    expect(editProblem({ ...form, full: ' ' })).toMatch(/name/);
    expect(editProblem({ ...form, birthday: '2 December' })).toMatch(/birthday/);
  });
});
