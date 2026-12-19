/**
 * @file mePerson.test.ts
 * @description Tests that the signed-in person comes from the household when it has them and from the auth record before that.
 */
import { describe, expect, it } from 'vitest';
import type { Household } from '@/api';
import { meAsPerson } from './mePerson';

const me = { id: 'u1', email: 'jelle@harbour.test', name: 'Jelle', initial: 'J' };
const household: Household = {
  id: 'h',
  name: 'Home',
  timeZone: 'Europe/Amsterdam',
  people: [{ id: 'u1', name: 'Jelle', initial: 'J', hue: 'blue', role: 'adult', admin: true, email: 'jelle@harbour.test', hasSignIn: true, birthDate: '', schoolGroup: '' }],
};

describe('meAsPerson', () => {
  it('is nobody when signed out', () => {
    expect(meAsPerson(null, household)).toBeNull();
  });

  it('takes the household entry, with the hue and the admin flag', () => {
    expect(meAsPerson(me, household)).toMatchObject({ hue: 'blue', admin: true });
  });

  it('falls back to the auth record before the household loads', () => {
    expect(meAsPerson(me, null)).toMatchObject({ name: 'Jelle', initial: 'J', hue: 'gray', admin: false });
  });
});
