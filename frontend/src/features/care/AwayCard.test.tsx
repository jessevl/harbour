/**
 * @file AwayCard.test.tsx
 * @description The plan's Away card: every stretch with who is away and the days, Remove for adults (through the care store), "Add away days" opening the form with the adults and helpers to choose from and the person who opened it chosen, and nothing to change for someone who may not.
 */
import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeAll, describe, expect, it, vi } from 'vitest';
import type { AwayRow } from '@/api/careTypes';
import type { Person } from '@/api/types';
import { registerHarbourIcons } from '@/icons/harbourIcons';
import { peopleById } from '@/ui/care/careWords';
import { AwayCard } from './AwayCard';

const openForm = vi.hoisted(() => vi.fn());
vi.mock('./useCareForm', () => ({ useOpenCareForm: () => openForm }));
const store = vi.hoisted(() => ({ removeAway: vi.fn(async () => undefined) }));
vi.mock('@/stores/careStore', () => ({ useCareStore: { getState: () => store } }));

const person = (id: string, name: string, role: Person['role']): Person => ({ id, name, initial: name.charAt(0), hue: 'blue', role, admin: false, email: '', hasSignIn: false, birthDate: '', schoolGroup: '' });
const jelle = person('j', 'Jelle', 'adult');
const oma = person('r', 'Oma', 'contact');
const opa = person('h', 'Opa', 'contact');
const people = peopleById([jelle, oma, opa]);
const away: AwayRow[] = [
  { id: 'a1', people: ['r', 'h'], from: '2026-11-13', to: '2026-11-13' },
  { id: 'a2', people: ['j'], from: '2026-11-23', to: '2026-12-06' },
];

describe('AwayCard', () => {
  beforeAll(() => registerHarbourIcons());

  it('lists everyone’s away days and removes one', async () => {
    render(<AwayCard away={away} candidates={[jelle, oma, opa]} people={people} me="j" canEdit today="2026-11-11" />);
    const rows = screen.getByRole('list', { name: 'Away days' }).querySelectorAll('li');
    expect(rows[0]).toHaveTextContent('Oma and Opa · 13 Nov');
    expect(rows[1]).toHaveTextContent('Jelle · 23 Nov to 6 Dec');
    fireEvent.click(screen.getByRole('button', { name: 'Remove away days: Jelle · 23 Nov to 6 Dec' }));
    await waitFor(() => expect(store.removeAway).toHaveBeenCalledWith('a2'));
  });

  it('opens the form with the person who opened it chosen', () => {
    render(<AwayCard away={[]} candidates={[jelle, oma, opa]} people={people} me="j" canEdit today="2026-11-11" />);
    expect(screen.getByText('Nobody is away.')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: 'Add away days' }));
    expect(openForm).toHaveBeenCalledWith({ kind: 'away', people: [jelle, oma, opa], chosen: ['j'], today: '2026-11-11' });
  });

  it('offers nothing to change to someone who may not', () => {
    render(<AwayCard away={away} candidates={[jelle, oma, opa]} people={people} me="j" canEdit={false} today="2026-11-11" />);
    expect(screen.queryByRole('button')).toBeNull();
  });
});
