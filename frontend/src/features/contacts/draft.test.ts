/**
 * @file draft.test.ts
 * @description The New contact draft: what a parse fills in, that typed parts survive the next parse, the Create button's label, and the requests built for a home (the address once, on the home) and for a person.
 */
import { describe, expect, it } from 'vitest';
import type { ParseResult } from '@/api/contactsTypes';
import { applyParse, buildCard, buildHome, canCreate, createLabel, emptyDraft, NOTHING_TOUCHED, typeName, typePart } from './draft';

const BENALI: ParseResult = {
  kind: 'home',
  home: { kind: 'group', name: { full: 'The Benali home' }, addresses: [{ street: 'Kerkstraat 12', locality: 'Breda' }] },
  members: [
    { card: { name: { full: 'Fatima Benali' }, phones: [{ value: '+31612345678' }], emails: [{ value: 'fatima@example.org' }] }, role: 'parent' },
    { card: { name: { full: 'Yara Benali' } }, role: 'child' },
  ],
  knowsVia: [{ person: 'pip', how: 'both in Egeltjes' }],
  spans: [],
  matches: [],
};

describe('applyParse', () => {
  it('fills the home, its members, the address and who knows it from the parse', () => {
    const d = applyParse(emptyDraft('fam', 'school'), BENALI);
    expect(d.mode).toBe('home');
    expect(d.name).toBe('The Benali home');
    expect(d.members.map((m) => [m.name, m.role])).toEqual([['Fatima Benali', 'parent'], ['Yara Benali', 'child']]);
    expect(d.address).toBe('Kerkstraat 12, Breda');
    expect(d.knowsVia).toEqual([{ person: 'pip', how: 'both in Egeltjes' }]);
    expect(createLabel(d)).toBe('Create the Benali home');
  });

  it('leaves a part the person typed alone', () => {
    const typed = { ...emptyDraft('fam', 'school'), name: 'The Benalis', touched: { ...NOTHING_TOUCHED, name: true } };
    expect(applyParse(typed, BENALI).name).toBe('The Benalis');
  });

  it('turns a lone name into a person', () => {
    const d = applyParse(emptyDraft('fam', ''), { kind: 'person', card: { name: { full: 'Eva Smit' } }, knowsVia: [], spans: [], matches: [] });
    expect(d.mode).toBe('person');
    expect(createLabel(d)).toBe('Create Eva Smit');
    expect(canCreate(d)).toBe(true);
  });
});

describe('requests', () => {
  it('builds the home with the address once and its members as new cards', () => {
    const body = buildHome(applyParse(emptyDraft('fam', 'school'), BENALI));
    expect(body.book).toBe('fam');
    expect(body.folder).toBe('school');
    expect(body.home.addresses).toEqual([{ street: 'Kerkstraat 12', locality: 'Breda' }]);
    expect(body.members).toHaveLength(2);
    expect(body.members[0]).toMatchObject({ role: 'parent', card: { name: { full: 'Fatima Benali', given: 'Fatima', family: 'Benali' } } });
    expect(JSON.stringify(body.members)).not.toContain('Kerkstraat');
  });

  it('builds a person with their parsed details', () => {
    const d = applyParse(emptyDraft('fam', ''), { kind: 'person', card: { name: { full: 'Eva Smit' }, phones: [{ value: '+31600000000' }] }, knowsVia: [], spans: [], matches: [] });
    expect(buildCard(d)).toMatchObject({ kind: 'individual', name: { full: 'Eva Smit' }, phones: [{ value: '+31600000000' }] });
  });
});

describe('a person typed by hand', () => {
  it('starts as a person with a phone and an e-mail field', () => {
    const d = emptyDraft('fam', '');
    expect(d.mode).toBe('person');
    expect(d.phones).toHaveLength(1);
    expect(d.emails).toHaveLength(1);
  });

  it('builds the card from the typed name, numbers and addresses with their kinds, leaving empty rows out', () => {
    let d = typeName(emptyDraft('fam', ''), 'Eva Smit');
    d = { ...d, phones: [{ key: 'p', base: {}, value: '06 1234 5678', types: ['cell'] }] };
    expect(buildCard(d)).toEqual({ kind: 'individual', name: { full: 'Eva Smit', given: 'Eva', family: 'Smit' }, phones: [{ value: '06 1234 5678', types: ['cell'] }] });
  });

  it('lets the person correct the first and last name, and the name follows', () => {
    const d = typePart(typePart(typeName(emptyDraft('fam', ''), 'Eva van der Berg'), { given: 'Eva' }), { family: 'van der Berg' });
    expect([d.name, d.given, d.family]).toEqual(['Eva van der Berg', 'Eva', 'van der Berg']);
    const swapped = typePart(typePart(typeName(emptyDraft('fam', ''), 'Benali Fatima'), { given: 'Fatima' }), { family: 'Benali' });
    expect([swapped.name, swapped.given, swapped.family]).toEqual(['Fatima Benali', 'Fatima', 'Benali']);
    expect(buildCard(swapped).name).toEqual({ full: 'Fatima Benali', given: 'Fatima', family: 'Benali' });
  });

  it('keeps a name written in its own words when a part is corrected', () => {
    const parts = typePart(typePart(emptyDraft('fam', ''), { given: 'Amber' }), { family: 'de Wit' });
    expect(parts.name).toBe('Amber de Wit');
    const own = typeName(parts, 'Juf Amber');
    expect([own.given, own.family]).toEqual(['Amber', 'de Wit']);
    expect(typePart(own, { family: 'de Wit-Jansen' }).name).toBe('Juf Amber');
  });
});

describe('a paste for a person', () => {
  const EVA: ParseResult = { kind: 'person', card: { name: { full: 'Eva Smit', given: 'Eva', family: 'Smit' }, phones: [{ value: '+31600000000', types: ['cell'] }], emails: [{ value: 'eva@example.org' }] }, knowsVia: [], spans: [], matches: [] };

  it('fills the name parts, the numbers and the addresses', () => {
    const d = applyParse(emptyDraft('fam', ''), EVA);
    expect([d.given, d.family]).toEqual(['Eva', 'Smit']);
    expect(d.phones.map((r) => [r.value, r.types])).toEqual([['+31600000000', ['cell']]]);
    expect(d.emails.map((r) => r.value)).toEqual(['eva@example.org']);
  });

  it('leaves the parts, numbers and addresses the person typed alone', () => {
    const typed = typePart(applyParse(emptyDraft('fam', ''), EVA), { family: 'Smit-de Vries' });
    const mine = { ...typed, emails: [{ key: 'k', base: {}, value: 'eva@work.example', types: ['work'] }], touched: { ...typed.touched, emails: true } };
    const again = applyParse(mine, { ...EVA, card: { ...EVA.card, emails: [{ value: 'other@example.org' }] } });
    expect(again.family).toBe('Smit-de Vries');
    expect(again.emails.map((r) => r.value)).toEqual(['eva@work.example']);
  });
});

