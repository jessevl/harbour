/**
 * @file recipientRank.test.ts
 * @description Tests for the suggestion order: a person whose name matches before a home that only holds them.
 */
import { describe, expect, it } from 'vitest';
import type { RecipientHit } from '@/api/composeTypes';
import { rankHits } from './recipientRank';

const person = (name: string, address = `${name.split(' ')[0]?.toLowerCase()}@x.org`): RecipientHit => ({ kind: 'person', home: '', name, address, card: '', members: [], homes: [] });
const home = (name: string): RecipientHit => ({ kind: 'home', home: name, name, address: '', card: '', members: [{ name: 'Koos', address: 'koos@x.org', role: '' }, { name: 'Amber', address: 'amber@x.org', role: '' }], homes: [] });

describe('rankHits', () => {
  it('puts the person Koos before a home that holds him', () => {
    const out = rankHits([home('The Bakker home'), person('Koos Bakker')], 'koos');
    expect(out.map((h) => h.name)).toEqual(['Koos Bakker', 'The Bakker home']);
  });
  it('puts the person first when both match the typed word equally', () => {
    expect(rankHits([home('The Bakker home'), person('Koos Bakker')], 'bakker')[0]?.kind).toBe('person');
  });
  it('puts a home first when the text matches its name better', () => {
    const out = rankHits([person('Koos Bakker'), home('Bakker')], 'bakker');
    expect(out[0]?.name).toBe('Bakker');
  });
  it('keeps the server order for equal matches', () => {
    expect(rankHits([person('Anne One'), person('Anne Two')], 'anne').map((h) => h.name)).toEqual(['Anne One', 'Anne Two']);
  });
});
