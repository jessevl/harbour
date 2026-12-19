/**
 * @file SickForm.test.tsx
 * @description The sick sheet names the day it was opened for, in the household's zone: "Nina is ill today", "tomorrow", "on Tuesday 17 November", and "was ill" for a day gone.
 */
import { render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { Person } from '@/api/types';
import { useHouseholdStore } from '@/stores/householdStore';
import { SickForm } from './SickForm';

vi.mock('@/api/careApi', async (importOriginal) => ({ ...(await importOriginal<typeof import('@/api/careApi')>()), getSick: () => new Promise(() => undefined) }));
vi.mock('@/lib/calendarDates', async (importOriginal) => ({ ...(await importOriginal<typeof import('@/lib/calendarDates')>()), nowIn: () => ({ date: '2026-11-13', minutes: 600 }) }));

const nina: Person = { id: 'n', name: 'Nina', initial: 'N', hue: 'blue', role: 'kid', admin: false, email: '', hasSignIn: false, birthDate: '', schoolGroup: '' };

beforeEach(() => useHouseholdStore.setState({ household: { id: 'h', name: 'Home', timeZone: 'Europe/Amsterdam', people: [nina] } as never }));

describe('SickForm', () => {
  it.each([
    ['2026-11-13', 'Nina is ill today'],
    ['2026-11-14', 'Nina is ill tomorrow'],
    ['2026-11-17', 'Nina is ill on Tuesday 17 November'],
    ['2026-11-12', 'Nina was ill yesterday'],
  ])('names the day %s', (date, title) => {
    render(<SickForm child="n" date={date} people={[nina]} placeNames={new Map()} onClose={() => undefined} />);
    expect(screen.getByRole('dialog', { name: title })).toBeInTheDocument();
  });
});
