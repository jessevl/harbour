/**
 * @file personDraft.test.ts
 * @description Tests the add-a-person form's checks and its request body: a name is needed, a kid's birth date must be a real date, and only kids send a birth date and a group.
 */
import { describe, expect, it } from 'vitest';
import { EMPTY_DRAFT, draftProblem, draftToPerson, roleLabel } from './personDraft';

describe('draftProblem', () => {
  it('asks for a name', () => {
    expect(draftProblem(EMPTY_DRAFT)).toMatch(/name/);
    expect(draftProblem({ ...EMPTY_DRAFT, name: '  Mila ' })).toBeNull();
  });

  it('accepts a kid without a birth date and rejects one that does not exist', () => {
    expect(draftProblem({ ...EMPTY_DRAFT, name: 'Nina', role: 'kid' })).toBeNull();
    expect(draftProblem({ ...EMPTY_DRAFT, name: 'Nina', role: 'kid', birthDate: '2017-03-02' })).toBeNull();
    expect(draftProblem({ ...EMPTY_DRAFT, name: 'Nina', role: 'kid', birthDate: '2017-02-31' })).toMatch(/date/);
    expect(draftProblem({ ...EMPTY_DRAFT, name: 'Nina', role: 'kid', birthDate: '2 March' })).toMatch(/date/);
  });
});

describe('draftToPerson', () => {
  it('trims, and sends birth date and group only for a kid', () => {
    expect(draftToPerson({ name: ' Nina ', role: 'kid', birthDate: '2017-03-02', schoolGroup: ' group 5 ' })).toEqual({ name: 'Nina', role: 'kid', birthDate: '2017-03-02', schoolGroup: 'group 5' });
    expect(draftToPerson({ name: 'Mila', role: 'adult', birthDate: '2017-03-02', schoolGroup: 'x' })).toEqual({ name: 'Mila', role: 'adult' });
  });
  it('sends admin only for an adult who is one', () => {
    expect(draftToPerson({ name: 'Mila', role: 'adult', birthDate: '', schoolGroup: '', admin: true })).toEqual({ name: 'Mila', role: 'adult', admin: true });
    expect(draftToPerson({ name: 'Mila', role: 'adult', birthDate: '', schoolGroup: '', admin: false })).toEqual({ name: 'Mila', role: 'adult' });
    expect(draftToPerson({ name: 'Pip', role: 'kid', birthDate: '', schoolGroup: '', admin: true })).toEqual({ name: 'Pip', role: 'kid' });
  });
});

describe('roleLabel', () => {
  it('names an admin as one', () => {
    expect(roleLabel('adult', true)).toBe('Admin');
    expect(roleLabel('kid', false)).toBe('Kid');
    expect(roleLabel('adult', false)).toBe('Member');
  });
});
